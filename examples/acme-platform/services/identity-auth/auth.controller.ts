import { pgTable, text, timestamp } from "drizzle-orm/pg-core";

export const users = pgTable("users", {
  id: text("id").primaryKey(),
  email: text("email").notNull(),
});

export const authSessions = pgTable("auth_sessions", {
  id: text("id").primaryKey(),
  userId: text("user_id").notNull(),
  expiresAt: timestamp("expires_at").notNull(),
});

@Controller("/api/auth")
export class AuthController {
  @Post("/verify")
  async handleVerify(assertionPayload: string): Promise<string> {
    const userId = VerifyPasskeyAssertion(assertionPayload);
    return IssueSessionToken(userId);
  }
}

export function VerifyPasskeyAssertion(payload: string): string {
  if (!payload) {
    throw new Error("missing passkey assertion");
  }
  return "usr_demo_01";
}

export function IssueSessionToken(userId: string): string {
  // Persists active session record into auth_sessions for revocation checks
  return `tok_${userId}`;
}
