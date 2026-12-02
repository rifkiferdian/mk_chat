document.addEventListener("alpine:init", () => {
  Alpine.data("shell", () => ({
    dark: localStorage.getItem("theme") === "dark",
    init() { this.applyTheme(); },
    toggleTheme() { this.dark = !this.dark; localStorage.setItem("theme", this.dark ? "dark" : "light"); this.applyTheme(); },
    applyTheme() { document.documentElement.classList.toggle("dark", this.dark); }
  }));
});
