import { code128Bars } from "./barcode";

// SVG barcode; the text under it is the same value, for reading by eye.
export function Barcode({ value, height = 28 }: { value: string; height?: number }) {
  const result = code128Bars(value);
  if (!result) return null;
  return <svg viewBox={`0 0 ${result.width} ${height}`} width="100%" height={height} preserveAspectRatio="none" shapeRendering="crispEdges" role="img" aria-label={`Barcode ${value}`}>
    {result.bars.map(([x, w]) => <rect key={x} x={x} y="0" width={w} height={height} fill="black" />)}
  </svg>;
}
