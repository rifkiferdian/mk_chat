/** @type {import('tailwindcss').Config} */
module.exports = {
  content: ["./web/templates/**/*.html", "./web/assets/js/**/*.js"],
  darkMode: "class",
  theme: {
    extend: {
      colors: {
        brand: {
          50: "#fff7ed",
          100: "#ffedd5",
          200: "#fed7aa",
          300: "#fdba74",
          400: "#fb923c",
          500: "#ff7a00",
          600: "#f56800",
          700: "#dd5200",
          800: "#b93f00",
          900: "#8f3000",
          950: "#4a1600"
        }
      },
      fontFamily: { sans: ["Roboto", "ui-sans-serif", "system-ui"] }
    }
  },
  plugins: []
};
