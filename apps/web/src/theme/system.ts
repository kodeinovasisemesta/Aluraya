import { createSystem, defaultConfig, defineConfig } from "@chakra-ui/react";

const config = defineConfig({
  theme: {
    tokens: {
      fonts: {
        body: { value: "'Inter', 'Segoe UI', sans-serif" },
        heading: { value: "'Inter', 'Segoe UI', sans-serif" }
      },
      colors: {
        brand: {
          50: { value: "#edf8f3" }, 100: { value: "#d3ece0" },
          200: { value: "#aed7c4" }, 300: { value: "#80b99f" },
          400: { value: "#4f987a" }, 500: { value: "#267458" },
          600: { value: "#185840" }, 700: { value: "#164b38" },
          800: { value: "#183d30" }, 900: { value: "#142e25" },
          950: { value: "#0b1c15" }
        }
      }
    },
    semanticTokens: {
      colors: {
        brand: {
          solid: { value: "{colors.brand.700}" },
          contrast: { value: "white" },
          fg: { value: "{colors.brand.700}" },
          subtle: { value: "{colors.brand.50}" },
          muted: { value: "{colors.brand.100}" },
          emphasized: { value: "{colors.brand.200}" },
          focusRing: { value: "{colors.brand.500}" }
        }
      }
    }
  }
});
export const system = createSystem(defaultConfig, config);
