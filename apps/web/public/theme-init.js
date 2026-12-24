// Apply the saved (or system) theme before first paint to avoid a flash of the wrong theme.
(function () {
  try {
    var s = localStorage.getItem("campusos.theme");
    var dark = s ? s === "dark" : window.matchMedia("(prefers-color-scheme: dark)").matches;
    document.documentElement.classList.toggle("dark", dark);
  } catch (e) {}
})();
