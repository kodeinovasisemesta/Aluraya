export type User = {
  id: string; email: string; name: string; role: string;
  facility_id: string; unit_id: string; active: boolean; mfa_enabled: boolean;
  role_name?: string; permissions?: string[] | null;
};
export type Session = {
  user: User; csrf_token: string; mfa_setup_required: boolean; permissions: string[];
  local_demo_password_only?: boolean;
};
export type AuditEvent = {
  id: string; action: string; actor_id?: string; actor_ref?: string;
  resource_id?: string; object_id?: string; created_at?: string; occurred_at?: string;
  outcome?: string; facility_id?: string;
};

export class ApiError extends Error {
  constructor(public status: number, message: string, public code?: string, public field?: string) { super(message); }
}
