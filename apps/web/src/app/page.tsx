import { redirect } from "next/navigation";
import { roleHome } from "@/lib/role-navigation";
import { getSession } from "@/lib/api/server";

export default async function Home() {
  const session = await getSession();
  redirect(!session ? "/login" : session.mfa_setup_required ? "/security" : roleHome(session.user.role));
}
