import { createSystem, defaultConfig, defineConfig } from "@chakra-ui/react";
import { palette } from "./palette";

const font = "var(--font-inter), 'Inter', 'Segoe UI', sans-serif";

const config = defineConfig({
  // Inter: angka sama lebar, 0 bergaris, l berekor, I berkait — agar No. RM, NIK dan dosis tidak salah baca.
  globalCss: { "*": { fontFeatureSettings: "\"tnum\" 1, \"zero\" 1, \"cv05\" 1, \"cv08\" 1" } },
  theme: {
    tokens: {
      fonts: { body: { value: font }, heading: { value: font } },
      colors: {
        // Ramp biru "Samudra": 600 = warna utama, 900 = sidebar.
        brand: {
          50: { value: palette.tint }, 100: { value: "#CCE9F5" },
          200: { value: "#99D2EA" }, 300: { value: "#5DB6DA" },
          400: { value: "#2A99C6" }, 500: { value: "#0A87BA" },
          600: { value: palette.primary }, 700: { value: palette.primaryStrong },
          800: { value: "#0A4566" }, 900: { value: palette.sidebar },
          950: { value: "#061C2A" }
        }
      }
    },
    semanticTokens: {
      colors: {
        brand: {
          solid: { value: "{colors.brand.600}" },
          contrast: { value: "white" },
          fg: { value: "{colors.brand.700}" },
          subtle: { value: "{colors.brand.50}" },
          muted: { value: "{colors.brand.100}" },
          emphasized: { value: "{colors.brand.200}" },
          focusRing: { value: "{colors.brand.600}" }
        },
        bg: {
          DEFAULT: { value: palette.card },
          page: { value: palette.page },
          card: { value: palette.card }
        },
        fg: {
          DEFAULT: { value: palette.text },
          muted: { value: palette.textMuted }
        },
        border: {
          DEFAULT: { value: palette.line },
          line: { value: palette.line }
        },
        sidebar: {
          bg: { value: palette.sidebar },
          fg: { value: palette.sidebarFg },
          hover: { value: palette.sidebarHover },
          active: { value: palette.primary }
        }
      }
    }
  }
});
export const system = createSystem(defaultConfig, config);
