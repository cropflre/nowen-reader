(function () {
  try {
    var saved = localStorage.getItem("app-theme");
    var scheme = saved === "light" || saved === "dark" ? saved : "dark";
    var html = document.documentElement;
    html.classList.remove("dark", "light");
    html.classList.add(scheme);
    var meta = document.querySelector('meta[name="color-scheme"]');
    if (meta) {
      meta.setAttribute("content", saved === "system" ? "light dark" : scheme);
      if (saved === "system") {
        var prefersDark = window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches;
        html.classList.remove("dark", "light");
        html.classList.add(prefersDark ? "dark" : "light");
      }
    }
  } catch (e) {
    // Ignore storage access errors (e.g. blocked site data)
  }
})();
