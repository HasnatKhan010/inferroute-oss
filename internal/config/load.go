package config

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	configFileLimit = 1 << 20
	secretFileLimit = 4 << 10
	yamlStringTag   = "!!str"
)

// Options supplies process arguments and injectable sources. Nil functions use
// os.LookupEnv and os.Open. No other package needs to read the environment.
type Options struct {
	Args      []string
	LookupEnv func(string) (string, bool)
	OpenFile  func(context.Context, string) (io.ReadCloser, error)
}

// Result separates process modes from validated runtime settings. Config is
// populated only for normal startup and CheckConfig; Help and Version do no I/O.
type Result struct {
	Config      Config
	Version     bool
	Help        bool
	CheckConfig bool
}

type arguments struct {
	values     map[string]string
	configFile string
	fileSet    bool
	result     Result
}

// Load applies defaults, YAML, environment and flags in that order, then
// validates. Errors intentionally omit parser diagnostics and filesystem paths,
// which can contain credentials even when the input is malformed.
func Load(ctx context.Context, opts Options) (Result, error) {
	c := Defaults()
	fs := fields(&c)
	args, err := parseArgs(opts.Args, fs)
	if err != nil {
		return Result{}, err
	}
	if args.result.Help || args.result.Version {
		return args.result, nil
	}
	if opts.LookupEnv == nil {
		opts.LookupEnv = os.LookupEnv
	}
	if opts.OpenFile == nil {
		opts.OpenFile = openFile
	}
	if !args.fileSet {
		args.configFile, args.fileSet = opts.LookupEnv("INFERROUTE_CONFIG_FILE")
	}
	if args.fileSet {
		data, readErr := readBounded(ctx, opts.OpenFile, args.configFile, "config_file", configFileLimit)
		if readErr != nil {
			return Result{}, readErr
		}
		if err := loadYAML(data, fs); err != nil {
			return Result{}, err
		}
	}
	for _, f := range fs {
		if value, ok := opts.LookupEnv(envName(f.name)); ok {
			if err := f.set(value); err != nil {
				return Result{}, err
			}
		}
		if value, ok := args.values[f.name]; ok {
			if err := f.set(value); err != nil {
				return Result{}, err
			}
		}
	}
	if err := loadSecrets(ctx, opts, &c); err != nil {
		return Result{}, err
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if err := c.Validate(); err != nil {
		return Result{}, err
	}
	args.result.Config = c
	return args.result, nil
}

func envName(name string) string { return "INFERROUTE_" + strings.ToUpper(name) }

func parseArgs(args []string, fs []field) (arguments, error) {
	out := arguments{values: make(map[string]string)}
	known := make(map[string]field, len(fs))
	for _, f := range fs {
		known[strings.ReplaceAll(f.name, "_", "-")] = f
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" && i == len(args)-1 {
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			return arguments{}, invalid("arguments", "positional arguments are not supported; use -help")
		}
		name, value, hasValue := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-"), "=")
		f, ok := known[name]
		mode := name == "version" || name == "check-config" || name == "help" || name == "h"
		if !ok && !mode && name != "config" {
			return arguments{}, invalid("arguments", "unknown flag; use -help (secrets are environment/file only)")
		}
		if !hasValue {
			if mode || f.kind == "boolean" {
				value = trueValue
			} else {
				i++
				if i >= len(args) || strings.HasPrefix(args[i], "-") {
					return arguments{}, invalid(strings.ReplaceAll(name, "-", "_"), "flag requires a value")
				}
				value = args[i]
			}
		}
		switch {
		case mode:
			if err := setMode(&out.result, name, value); err != nil {
				return arguments{}, err
			}
		case name == "config":
			out.configFile, out.fileSet = value, true
		default:
			out.values[f.name] = value
		}
	}
	return out, nil
}

func setMode(result *Result, name, value string) error {
	if value != trueValue && value != falseValue {
		return invalid(name, "must be true or false")
	}
	switch name {
	case "version":
		result.Version = value == trueValue
	case "check-config":
		result.CheckConfig = value == trueValue
	case "help", "h":
		result.Help = value == trueValue
	}
	return nil
}

// Help describes the CLI from the same catalogue used to parse it.
func Help() string {
	var out strings.Builder
	out.WriteString("Usage: gateway [flags]\n  -version\n  -help\n  -check-config\n  -config <YAML file>\n")
	c := Defaults()
	for _, f := range fields(&c) {
		out.WriteString("  -" + strings.ReplaceAll(f.name, "_", "-") + " <" + f.kind + ">\n")
	}
	out.WriteString("Precedence: defaults < YAML < environment < flags.\nSecrets: environment or mounted _FILE only. See docs/deployment/local.md.\n")
	return out.String()
}

func openFile(ctx context.Context, path string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// The path is explicitly selected by the operator, not an HTTP input.
	return os.Open(path)
}

func readBounded(ctx context.Context, open func(context.Context, string) (io.ReadCloser, error), path, fieldName string, limit int64) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if path == "" {
		return nil, invalid(fieldName, "must name a readable nonempty file")
	}
	r, err := open(ctx, path)
	if err != nil {
		return nil, invalid(fieldName, "must name a readable file")
	}
	data, readErr := io.ReadAll(io.LimitReader(r, limit+1))
	closeErr := r.Close()
	if readErr != nil || closeErr != nil {
		return nil, invalid(fieldName, "file must be readable and close successfully")
	}
	if int64(len(data)) > limit {
		return nil, invalid(fieldName, "file exceeds documented size limit")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return data, nil
}

func loadSecrets(ctx context.Context, opts Options, c *Config) error {
	for _, item := range []struct {
		name   string
		target *Secret
	}{
		{"api_key_pepper", &c.APIKeyPepper}, {"ip_pepper", &c.IPPepper},
	} {
		value, present := opts.LookupEnv(envName(item.name))
		path, filePresent := opts.LookupEnv(envName(item.name) + "_FILE")
		if present && filePresent {
			return invalid(item.name, "use either the environment value or _FILE, never both")
		}
		if filePresent {
			data, err := readBounded(ctx, opts.OpenFile, path, item.name+"_file", secretFileLimit)
			if err != nil {
				return err
			}
			// Mounted secrets commonly have one terminal LF or CRLF. Preserve all
			// other whitespace: silently changing a credential changes its HMAC.
			value = string(data)
			if strings.HasSuffix(value, "\n") {
				value = strings.TrimSuffix(strings.TrimSuffix(value, "\n"), "\r")
			}
		}
		if (present || filePresent) && len(value) < 32 {
			return invalid(item.name, "must contain at least 32 bytes when supplied")
		}
		*item.target = NewSecret(value)
	}
	return nil
}

func loadYAML(data []byte, fs []field) error {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := decoder.Decode(&doc); err != nil {
		return invalid("config_file", "must contain one valid YAML mapping")
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return invalid("config_file", "must contain exactly one YAML document")
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode || root.Tag != "!!map" || root.Anchor != "" {
		return invalid("config_file", "must contain a flat YAML mapping")
	}
	known := make(map[string]field, len(fs))
	for _, f := range fs {
		known[f.name] = f
	}
	seen := make(map[string]bool, len(root.Content)/2)
	for i := 0; i < len(root.Content); i += 2 {
		key, value := root.Content[i], root.Content[i+1]
		f, ok := known[key.Value]
		if !ok || key.Kind != yaml.ScalarNode || key.Tag != yamlStringTag || key.Anchor != "" {
			return invalid("config_file", "contains an unknown field; only documented non-secret runtime fields are allowed")
		}
		if seen[f.name] {
			return invalid(f.name, "must appear only once in the YAML mapping")
		}
		seen[f.name] = true
		if value.Anchor != "" || value.Kind != yaml.ScalarNode ||
			(value.Tag != yamlStringTag && value.Tag != "!!bool" && value.Tag != "!!int") {
			return invalid(f.name, "must be a scalar without anchors, aliases, nulls or custom tags; lists use comma-separated strings")
		}
		if (f.kind == "string" || f.kind == "list" || f.kind == "duration") && value.Tag != yamlStringTag {
			return invalid(f.name, "must be a string")
		}
		if err := f.set(value.Value); err != nil {
			return err
		}
	}
	return nil
}
