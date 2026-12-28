const $ = (selector) => document.querySelector(selector);
const all = (selector) => Array.from(document.querySelectorAll(selector));
const host = "http://127.0.0.1:18080";
const endpoints = all("[data-id]");
const commands = all("[data-shell]");
const nav = $("#nav");
const menu = $("#menu");
const omit = $("#omit");
let active = 0;
let windows = false;
const examples = [
  {
    path: "/ready",
    response: JSON.parse($("#response").textContent),
    note: $("#note").textContent,
  },
  {
    path: "/v1/models",
    response: {
      object: "list",
      data: [
        {
          id: "ir-chat-large",
          object: "model",
          created: 1772582400,
          owned_by: "inferroute",
        },
      ],
    },
    note: "The catalogue lists one logical model. It can be discovered before a provider is connected.",
  },
  {
    path: "/v1/chat/completions",
    status: "503 Service Unavailable",
    response: {
      error: {
        message: "No provider is currently available.",
        type: "api_error",
        code: "no_provider_available",
        request_id: "example",
      },
    },
    note: "Validation passed. The gateway still needs a connected provider to serve this model. Try omitting the model field.",
  },
  {
    path: "/health",
    response: { status: "ok" },
    note: "The process is running. Use /ready to check the configuration and model registry.",
  },
];
const invalid = {
  path: examples[2].path,
  status: "400 Bad Request",
  response: {
    error: {
      message: "Missing required parameter.",
      type: "invalid_request_error",
      param: "model",
      code: "missing_parameter",
      request_id: "example",
    },
  },
  note: "The gateway rejects this request before provider selection. Include the model field to pass validation.",
};

function highlight(target, text) {
  const fragment = document.createDocumentFragment();
  const token =
    /"(?:[^"\\]|\\.)*"|\b\d{5,}\b|\b(?:curl(?:\.exe)?|git|cd|go)\b/g;
  let pos = 0;
  for (const match of text.matchAll(token)) {
    fragment.append(text.slice(pos, match.index));
    const span = document.createElement("span");
    span.textContent = match[0];
    pos = match.index + match[0].length;
    span.className =
      match[0][0] === '"'
        ? text[pos] === ":"
          ? "key"
          : "value"
        : /^\d/.test(match[0])
          ? "number"
          : "cmd";
    fragment.append(span);
  }
  fragment.append(text.slice(pos));
  target.replaceChildren(fragment);
}
function display() {
  const chat = active === 2;
  const item = chat && omit.checked ? invalid : examples[active];
  $("#variant").hidden = !chat;
  const curl = windows ? "curl.exe" : "curl";
  $("#shellLabel").textContent = windows ? "PowerShell" : "Request";
  $("#outcome").textContent = chat
    ? omit.checked
      ? "Invalid"
      : "Unavailable"
    : ["Ready", "Catalogue", "", "Healthy"][active];
  $(".trace").classList.toggle("stopped", chat);
  if (
    typeof Element.prototype.animate === "function" &&
    !window.matchMedia("(prefers-reduced-motion: reduce)").matches
  ) {
    all(".trace svg").forEach((icon, n) =>
      icon.animate(
        [
          { opacity: 0.35, transform: "translateY(3px)" },
          { opacity: 1, transform: "translateY(0)" },
        ],
        { duration: 230, delay: n * 95 },
      ),
    );
  }
  let request = curl + " -i " + host + item.path;
  if (chat) {
    const body = {
      model: "ir-chat-large",
      messages: [{ role: "user", content: "hello" }],
    };
    if (omit.checked) delete body.model;
    const sep = " " + String.fromCharCode(92) + "\n  ";
    if (windows) {
      request =
        "curl.exe --% -i " +
        host +
        item.path +
        ' -H "Content-Type: application/json" -d "' +
        JSON.stringify(body).replaceAll('"', String.fromCharCode(92) + '"') +
        '"';
    } else {
      request +=
        sep +
        "-H 'Content-Type: application/json'" +
        sep +
        "-d '" +
        JSON.stringify(body) +
        "'";
    }
  }
  highlight($("#command"), request);
  highlight($("#response"), JSON.stringify(item.response, null, 2));
  $("#status").textContent = item.status || "200 OK";
  $("#status").classList.toggle("warning", chat);
  $("#note").textContent = item.note;
  highlight(
    $("#curl"),
    ["/ready", "/v1/models"]
      .map((path) => curl + " -i " + host + path)
      .join("\n"),
  );
}
function choose(items, selection) {
  items.forEach((button) =>
    button.setAttribute("aria-pressed", String(button === selection)),
  );
}
endpoints.forEach((button) =>
  button.addEventListener("click", () => {
    active = Number(button.dataset.id);
    choose(endpoints, button);
    display();
  }),
);
omit.addEventListener("change", display);
commands.forEach((button) =>
  button.addEventListener("click", () => {
    windows = button.dataset.shell === "win";
    choose(commands, button);
    display();
  }),
);
highlight($("#gateway"), $("#gateway").textContent);
display();
const steps = all(".step");
steps.forEach((step) =>
  step.addEventListener("click", () => {
    const open = step.getAttribute("aria-expanded") !== "true";
    for (const other of steps) {
      const expanded = open && other === step;
      other.setAttribute("aria-expanded", String(expanded));
      document.getElementById(other.getAttribute("aria-controls")).hidden =
        !expanded;
    }
  }),
);
let clearNotice;
all("[data-copy]").forEach((button) =>
  button.addEventListener("click", async () => {
    const target = document.getElementById(button.dataset.copy);
    const toast = $("#toast");
    try {
      await navigator.clipboard.writeText(target.textContent);
      toast.textContent = "Copied to clipboard";
    } catch {
      const range = document.createRange();
      range.selectNodeContents(target);
      const selection = window.getSelection();
      selection.removeAllRanges();
      selection.addRange(range);
      toast.textContent = "Text selected. Use your device’s copy command.";
    }
    clearTimeout(clearNotice);
    clearNotice = setTimeout(() => {
      toast.textContent = "";
    }, 2200);
  }),
);
function toggleMenu(open) {
  menu.setAttribute("aria-expanded", String(open));
  nav.classList.toggle("open", open);
}
menu.addEventListener("click", () => {
  const open = !nav.classList.contains("open");
  toggleMenu(open);
  if (open) nav.querySelector("a").focus();
});
document.addEventListener("keydown", (event) => {
  if (event.key === "Escape" && nav.classList.contains("open")) {
    toggleMenu(false);
    menu.focus();
  }
});
document.addEventListener("click", (event) => {
  if (!menu.contains(event.target)) toggleMenu(false);
});
document.addEventListener("focusin", (event) => {
  if (!event.target.closest("header")) toggleMenu(false);
});
const links = all("#nav a");
const sections = links.map((link) =>
  document.getElementById(link.hash.slice(1)),
);
let current;
function markLocation() {
  const atBottom =
    window.scrollY + window.innerHeight >=
    document.documentElement.scrollHeight - 3;
  const index = atBottom
    ? links.length - 1
    : sections.findLastIndex((el) => el.getBoundingClientRect().top <= 125);
  if (current === index) return;
  current = index;
  links.forEach((link, n) => {
    if (index === n) link.setAttribute("aria-current", "location");
    else link.removeAttribute("aria-current");
  });
}
window.addEventListener("scroll", markLocation, { passive: true });
window.addEventListener("resize", markLocation);
markLocation();
