/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{js,jsx}'],
  theme: {
    extend: {
      colors: {
        ink: '#1B1815',        // background, warm near-black
        panel: '#242019',      // card/panel background
        panel2: '#2C2620',     // slightly lighter panel (hover, nested)
        parchment: '#EDE7DD',  // primary text, warm off-white
        muted: '#8A8275',      // secondary text
        patina: '#6B8F71',     // verdigris accent - primary interactive
        patinaDim: '#4E6B54',
        amber: '#C98A3E',      // aged-copper accent - evidence/citation highlight
        rust: '#A6553A',       // conflict/warning
        hairline: '#3A342C',   // borders
      },
      fontFamily: {
        display: ['"Source Serif 4"', 'ui-serif', 'Georgia', 'serif'],
        body: ['Inter', 'ui-sans-serif', 'system-ui', 'sans-serif'],
        mono: ['"IBM Plex Mono"', 'ui-monospace', 'SFMono-Regular', 'monospace'],
      },
    },
  },
  plugins: [],
}
