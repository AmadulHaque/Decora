import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

const edition = process.env.VITE_EDITION === "public" ? "public" : "personal";

export default defineConfig({
  define: {
    __APP_EDITION__: JSON.stringify(edition),
  },
  plugins: [react()],
  build: {
    outDir: "dist",
    emptyOutDir: false,
  },
  server: {
    port: 34115,
    strictPort: true,
  },
});
