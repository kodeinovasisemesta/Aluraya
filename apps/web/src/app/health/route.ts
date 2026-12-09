export function GET() {
  return Response.json({ service: "aluraya-web", status: "ok" }, { headers: { "Cache-Control": "no-store" } });
}
