const response = document.querySelector("#response");
const note = document.querySelector("#note");
const statusText = document.querySelector("#status");
const examples = [
  [response.textContent, note.textContent],
  [
    JSON.stringify(
      {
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
      null,
      2,
    ),
    "The static catalogue lists one logical model. Listing a model does not guarantee live inference.",
  ],
  [
    JSON.stringify({ error: { code: "no_provider_available" } }, null, 2),
    "Error excerpt for a valid chat request. The adapters have been tested separately. Connecting them to the gateway is still in progress.",
  ],
];
const choices = document.querySelectorAll("[data-id]");
choices.forEach((button) =>
  button.addEventListener("click", () => {
    const id = Number(button.dataset.id);
    choices.forEach((item) =>
      item.setAttribute("aria-pressed", String(item === button)),
    );
    response.textContent = examples[id][0];
    note.textContent = examples[id][1];
    statusText.textContent = id === 2 ? "503 Service Unavailable" : "200 OK";
    statusText.classList.toggle("warning", id === 2);
  }),
);
document.querySelectorAll(".copy").forEach((button) => {
  button.setAttribute("aria-live", "polite");
  button.addEventListener("click", async () => {
    const target = document.getElementById(button.dataset.copy);
    try {
      await navigator.clipboard.writeText(target.textContent);
      button.textContent = "Copied";
    } catch {
      const range = document.createRange();
      range.selectNodeContents(target);
      const selection = window.getSelection();
      selection.removeAllRanges();
      selection.addRange(range);
      button.textContent = "Selected";
    }
    setTimeout(() => {
      button.textContent = "Copy";
    }, 2000);
  });
});
