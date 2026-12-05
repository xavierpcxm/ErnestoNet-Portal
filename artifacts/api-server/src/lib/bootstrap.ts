import { createHash } from "node:crypto";
import { db, users, auditLogs, sessions } from "@workspace/db";
import { eq, lt } from "drizzle-orm";
import { hashPassword } from "./password";

export async function bootstrapMaster(): Promise<"created" | "existing" | "skipped"> {
  if (!process.env["DATABASE_URL"]) return "skipped";
  const password = process.env["MASTER_BOOTSTRAP_PASSWORD"];
  if (!password) {
    throw new Error(
      "MASTER_BOOTSTRAP_PASSWORD is required when DATABASE_URL is configured",
    );
  }
  if (password.length < 12) {
    throw new Error("MASTER_BOOTSTRAP_PASSWORD must contain at least 12 characters");
  }

  const existing = await db
    .select({ id: users.id, role: users.role })
    .from(users)
    .where(eq(users.username, "ernestogm"))
    .limit(1);

  if (existing.length) {
    await db
      .update(users)
      .set({ role: "MASTER", protectedAccount: true, active: true })
      .where(eq(users.id, existing[0]!.id));
    return "existing";
  }

  const passwordHash = await hashPassword(password);
  const [created] = await db
    .insert(users)
    .values({
      username: "ernestogm",
      passwordHash,
      role: "MASTER",
      protectedAccount: true,
      active: true,
    })
    .returning({ id: users.id });

  if (created) {
    await db.insert(auditLogs).values({
      actorUserId: created.id,
      action: "MASTER_BOOTSTRAPPED",
      entityType: "user",
      entityId: created.id,
      details: "Conta MASTER criada por bootstrap seguro",
    });
  }
  return "created";
}

export async function purgeExpiredSessions(): Promise<void> {
  await db.delete(sessions).where(lt(sessions.expiresAt, new Date()));
}

export function hashSessionToken(token: string): string {
  return createHash("sha256").update(token).digest("hex");
}
