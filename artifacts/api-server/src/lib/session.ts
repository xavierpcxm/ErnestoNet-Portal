import {
  createHash,
  createHmac,
  randomBytes,
  timingSafeEqual,
} from "node:crypto";
import type { Request, Response, NextFunction } from "express";
import { db, users, sessions } from "@workspace/db";
import { and, eq, gt } from "drizzle-orm";

export type AuthRole = "MASTER" | "ADMIN" | "OPERATOR";
export type AuthUser = {
  id: string;
  username: string;
  role: AuthRole;
  protectedAccount: boolean;
};

declare global {
  namespace Express {
    interface Request {
      authUser?: AuthUser;
    }
  }
}

const COOKIE_NAME = "ernestonet_session";
const SESSION_DAYS = 7;

function getSigningSecret(): string {
  const secret = process.env["SESSION_SECRET"];
  if (!secret) throw new Error("SESSION_SECRET is required");
  if (secret.length < 32) throw new Error("SESSION_SECRET must contain at least 32 characters");
  return secret;
}

export function createSessionToken(): string {
  return randomBytes(32).toString("base64url");
}

function signToken(token: string): string {
  return createHmac("sha256", getSigningSecret()).update(token).digest("base64url");
}

export function setSessionCookie(res: Response, token: string): void {
  const secure = process.env["NODE_ENV"] === "production";
  res.cookie(COOKIE_NAME, `${token}.${signToken(token)}`, {
    httpOnly: true,
    secure,
    sameSite: "lax",
    maxAge: SESSION_DAYS * 24 * 60 * 60 * 1000,
    path: "/",
  });
}

export function clearSessionCookie(res: Response): void {
  res.clearCookie(COOKIE_NAME, {
    httpOnly: true,
    secure: process.env["NODE_ENV"] === "production",
    sameSite: "lax",
    path: "/",
  });
}

async function readSession(req: Request): Promise<AuthUser | null> {
  const raw = req.cookies?.[COOKIE_NAME] as string | undefined;
  if (!raw) return null;
  const separator = raw.lastIndexOf(".");
  if (separator < 1) return null;
  const token = raw.slice(0, separator);
  const signature = raw.slice(separator + 1);
  const expected = signToken(token);
  const signatureBuffer = Buffer.from(signature);
  const expectedBuffer = Buffer.from(expected);
  if (signatureBuffer.length !== expectedBuffer.length ||
      !timingSafeEqual(signatureBuffer, expectedBuffer)) return null;

  const tokenHash = createHash("sha256").update(token).digest("hex");
  const rows = await db
    .select({
      id: users.id,
      username: users.username,
      role: users.role,
      protectedAccount: users.protectedAccount,
      expiresAt: sessions.expiresAt,
    })
    .from(sessions)
    .innerJoin(users, eq(sessions.userId, users.id))
    .where(
      and(
        eq(sessions.tokenHash, tokenHash),
        gt(sessions.expiresAt, new Date()),
        eq(users.active, true),
      ),
    )
    .limit(1);
  if (!rows.length || !rows[0]) return null;
  const row = rows[0];
  return {
    id: row.id,
    username: row.username,
    role: row.role,
    protectedAccount: row.protectedAccount,
  };
}

export async function requireAuth(req: Request, res: Response, next: NextFunction): Promise<void> {
  try {
    const user = await readSession(req);
    if (!user) {
      res.status(401).json({ error: "Sessão inválida ou expirada" });
      return;
    }
    req.authUser = user;
    next();
  } catch (error) {
    res.status(503).json({ error: "Serviço de autenticação indisponível" });
  }
}

export function requireRoles(...roles: AuthRole[]) {
  return (req: Request, res: Response, next: NextFunction): void => {
    if (!req.authUser || !roles.includes(req.authUser.role)) {
      res.status(403).json({ error: "Permissão insuficiente" });
      return;
    }
    next();
  };
}
