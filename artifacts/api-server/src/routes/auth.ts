import { Router, type IRouter } from "express";
import { createHash } from "node:crypto";
import { and, eq } from "drizzle-orm";
import { db, users, sessions, auditLogs } from "@workspace/db";
import { verifyPassword, hashPassword } from "../lib/password";
import {
  clearSessionCookie,
  createSessionToken,
  requireAuth,
  setSessionCookie,
} from "../lib/session";

const router: IRouter = Router();
const attempts = new Map<string, { count: number; resetAt: number }>();

function rateLimit(ip: string): boolean {
  const now = Date.now();
  const entry = attempts.get(ip);
  if (!entry || entry.resetAt <= now) {
    attempts.set(ip, { count: 1, resetAt: now + 15 * 60 * 1000 });
    return true;
  }
  entry.count += 1;
  return entry.count <= 10;
}

router.post("/auth/login", async (req, res) => {
  const ip = req.ip || "unknown";
  if (!rateLimit(ip)) {
    res.status(429).json({ error: "Muitas tentativas. Aguarde e tente novamente." });
    return;
  }
  const username = typeof req.body?.username === "string" ? req.body.username.trim().toLowerCase() : "";
  const password = typeof req.body?.password === "string" ? req.body.password : "";
  if (!username || !password || username.length > 64 || password.length > 256) {
    res.status(400).json({ error: "Usuário e senha são obrigatórios" });
    return;
  }
  const rows = await db
    .select()
    .from(users)
    .where(and(eq(users.username, username), eq(users.active, true)))
    .limit(1);
  if (!rows.length) {
    res.status(401).json({ error: "Usuário ou senha inválidos" });
    return;
  }
  const user = rows[0]!;
  if (!(await verifyPassword(password, user.passwordHash))) {
    res.status(401).json({ error: "Usuário ou senha inválidos" });
    return;
  }
  const token = createSessionToken();
  const expiresAt = new Date(Date.now() + 7 * 24 * 60 * 60 * 1000);
  await db.insert(sessions).values({
    userId: user.id,
    tokenHash: createHash("sha256").update(token).digest("hex"),
    expiresAt,
  });
  await db.insert(auditLogs).values({
    actorUserId: user.id,
    action: "LOGIN",
    entityType: "session",
    details: "Login realizado",
    ipAddress: ip,
  });
  attempts.delete(ip);
  setSessionCookie(res, token);
  res.json({
    user: {
      id: user.id,
      username: user.username,
      role: user.role,
      protectedAccount: user.protectedAccount,
    },
  });
});

router.post("/auth/logout", requireAuth, async (req, res) => {
  const raw = req.cookies?.ernestonet_session as string | undefined;
  if (raw) {
    const token = raw.slice(0, raw.lastIndexOf("."));
    if (token) {
      await db.delete(sessions).where(eq(sessions.tokenHash, createHash("sha256").update(token).digest("hex")));
    }
  }
  await db.insert(auditLogs).values({
    actorUserId: req.authUser!.id,
    action: "LOGOUT",
    entityType: "session",
    ipAddress: req.ip,
  });
  clearSessionCookie(res);
  res.status(204).send();
});

router.get("/auth/me", requireAuth, (req, res) => {
  res.json({ user: req.authUser });
});

router.post("/auth/password", requireAuth, async (req, res) => {
  const currentPassword = typeof req.body?.currentPassword === "string" ? req.body.currentPassword : "";
  const newPassword = typeof req.body?.newPassword === "string" ? req.body.newPassword : "";
  if (newPassword.length < 12 || newPassword.length > 256) {
    res.status(400).json({ error: "A nova senha deve ter entre 12 e 256 caracteres" });
    return;
  }
  const rows = await db.select().from(users).where(eq(users.id, req.authUser!.id)).limit(1);
  if (!rows.length || !(await verifyPassword(currentPassword, rows[0]!.passwordHash))) {
    res.status(401).json({ error: "Senha atual inválida" });
    return;
  }
  await db.update(users).set({
    passwordHash: await hashPassword(newPassword),
    updatedAt: new Date(),
  }).where(eq(users.id, req.authUser!.id));
  await db.insert(auditLogs).values({
    actorUserId: req.authUser!.id,
    action: "PASSWORD_CHANGED",
    entityType: "user",
    entityId: req.authUser!.id,
    ipAddress: req.ip,
  });
  res.json({ ok: true });
});

export default router;
