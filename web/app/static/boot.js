import init from "/assets/app.js";

init({ module_or_path: new URL("/assets/app.wasm", import.meta.url) }).catch((error) => {
  console.error(error);
  document.querySelector(".boot p").textContent = "This browser could not open the book. Try updating it.";
});
