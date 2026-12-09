import { SecurityPanel } from "@/features/platform/security-panel";
import { BreakGlassPanel } from "@/features/platform/break-glass-panel";
export const metadata={title:"Keamanan akun"};
export default function Page(){return <><SecurityPanel/><BreakGlassPanel/></>;}
