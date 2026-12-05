import { Router, type IRouter } from "express";
import { and, count, desc, eq, ilike, or, sql } from "drizzle-orm";
import {
  db,
  customers,
  payments,
  routers,
  auditLogs,
  users,
  sessions,
} from "@workspace/db";
import { requireAuth, requireRoles } from "../lib/session";
import { hashPassword } from "../lib/password";

const router: IRouter = Router();
router.use("/admin", requireAuth, requireRoles("MASTER", "ADMIN", "OPERATOR"));

router.get("/admin/dashboard", async (_req, res) => {
  const [customerCount] = await db.select({ value: count() }).from(customers);
  const [paymentCount] = await db.select({ value: count() }).from(payments);
  const [routerCount] = await db.select({ value: count() }).from(routers);
  const [activeCustomerCount] = await db
    .select({ value: count() })
    .from(customers)
    .where(eq(customers.status, "ACTIVE"));
  const [expiredCustomerCount] = await db
    .select({ value: count() })
    .from(customers)
    .where(eq(customers.status, "EXPIRED"));
  const [blockedCustomerCount] = await db
    .select({ value: count() })
    .from(customers)
    .where(eq(customers.status, "BLOCKED"));
  const [activeSessionCount] = await db
    .select({ value: count() })
    .from(sessions)
    .where(sql`${sessions.expiresAt} > now()`);
  const [confirmedPaymentCount] = await db
    .select({ value: count() })
    .from(payments)
    .where(eq(payments.status, "CONFIRMED"));
  const [pendingPaymentCount] = await db
    .select({ value: count() })
    .from(payments)
    .where(eq(payments.status, "PENDING"));
  const paymentTotals = await db
    .select({
      status: payments.status,
      value: sql<string>`coalesce(sum(${payments.amount}), 0)`,
    })
    .from(payments)
    .groupBy(payments.status);
  const recentLogs = await db
    .select({
      id: auditLogs.id,
      action: auditLogs.action,
      entityType: auditLogs.entityType,
      entityId: auditLogs.entityId,
      createdAt: auditLogs.createdAt,
    })
    .from(auditLogs)
    .orderBy(desc(auditLogs.createdAt))
    .limit(10);

  res.json({
    totals: {
      customers: customerCount?.value ?? 0,
      activeCustomers: activeCustomerCount?.value ?? 0,
      expiredCustomers: expiredCustomerCount?.value ?? 0,
      blockedCustomers: blockedCustomerCount?.value ?? 0,
      activeSessions: activeSessionCount?.value ?? 0,
      payments: paymentCount?.value ?? 0,
      confirmedPayments: confirmedPaymentCount?.value ?? 0,
      pendingPayments: pendingPaymentCount?.value ?? 0,
      routers: routerCount?.value ?? 0,
    },
    paymentTotals,
    recentLogs,
  });
});

router.get("/admin/customers", async (req, res) => {
  const page = Math.min(Math.max(Number(req.query.page) || 1, 1), 100000);
  const allowedPageSizes = [10, 20, 50, 100];
  const requestedSize = Number(req.query.pageSize) || 20;
  const pageSize = allowedPageSizes.includes(requestedSize) ? requestedSize : 20;
  const offset = (page - 1) * pageSize;
  const search = typeof req.query.search === "string" ? req.query.search.trim() : "";
  const status = typeof req.query.status === "string" ? req.query.status : "";
  const searchFilter = search
    ? or(
        ilike(customers.name, `%${search}%`),
        ilike(customers.username, `%${search}%`),
        ilike(customers.phone, `%${search}%`),
      )
    : undefined;
  const statusFilter =
    ["ACTIVE", "PENDING", "EXPIRED", "BLOCKED"].includes(status)
      ? eq(customers.status, status as "ACTIVE" | "PENDING" | "EXPIRED" | "BLOCKED")
      : undefined;
  const where = and(searchFilter, statusFilter);
  const rows = await db
    .select()
    .from(customers)
    .where(where)
    .orderBy(desc(customers.createdAt))
    .limit(pageSize)
    .offset(offset);
  const [total] = await db.select({ value: count() }).from(customers).where(where);
  res.json({
    rows,
    pagination: {
      page,
      pageSize,
      total: total?.value ?? 0,
    },
  });
});

router.patch("/admin/customers/:id/block", requireRoles("MASTER", "ADMIN"), async (req, res) => {
  const id = String(req.params.id);
  const blocked = req.body?.blocked === true;
  const [updated] = await db.update(customers).set({
    status: blocked ? "BLOCKED" : "ACTIVE",
    updatedAt: new Date(),
  }).where(eq(customers.id, id)).returning();
  if (!updated) {
    res.status(404).json({ error: "Cliente não encontrado" });
    return;
  }
  await db.insert(auditLogs).values({
    actorUserId: req.authUser!.id,
    action: blocked ? "CUSTOMER_BLOCKED" : "CUSTOMER_UNBLOCKED",
    entityType: "customer",
    entityId: id,
    ipAddress: req.ip,
  });
  res.json({ customer: updated });
});

router.get("/admin/users", requireRoles("MASTER"), async (req, res) => {
  const page = Math.min(Math.max(Number(req.query.page) || 1, 1), 100000);
  const pageSize = [10, 20, 50, 100].includes(Number(req.query.pageSize))
    ? Number(req.query.pageSize)
    : 20;
  const offset = (page - 1) * pageSize;
  const rows = await db
    .select({
      id: users.id,
      username: users.username,
      role: users.role,
      protectedAccount: users.protectedAccount,
      active: users.active,
      createdAt: users.createdAt,
      updatedAt: users.updatedAt,
    })
    .from(users)
    .orderBy(desc(users.createdAt))
    .limit(pageSize)
    .offset(offset);
  const [total] = await db.select({ value: count() }).from(users);
  res.json({ rows, pagination: { page, pageSize, total: total?.value ?? 0 } });
});

router.post("/admin/users", requireRoles("MASTER"), async (req, res) => {
  const username = typeof req.body?.username === "string"
    ? req.body.username.trim().toLowerCase()
    : "";
  const password = typeof req.body?.password === "string" ? req.body.password : "";
  const role = req.body?.role;
  if (!/^[a-z0-9._-]{3,64}$/.test(username)) {
    res.status(400).json({ error: "Usuário inválido" });
    return;
  }
  if (password.length < 12 || password.length > 256) {
    res.status(400).json({ error: "A senha deve ter entre 12 e 256 caracteres" });
    return;
  }
  if (!["MASTER", "ADMIN", "OPERATOR"].includes(role)) {
    res.status(400).json({ error: "Role inválida" });
    return;
  }
  if (role === "MASTER") {
    res.status(403).json({ error: "Contas MASTER só podem ser criadas pelo bootstrap" });
    return;
  }
  const [created] = await db.insert(users).values({
    username,
    passwordHash: await hashPassword(password),
    role,
  }).returning({
    id: users.id,
    username: users.username,
    role: users.role,
    active: users.active,
  });
  await db.insert(auditLogs).values({
    actorUserId: req.authUser!.id,
    action: "USER_CREATED",
    entityType: "user",
    entityId: created?.id,
    ipAddress: req.ip,
  });
  res.status(201).json({ user: created });
});

router.patch("/admin/users/:id", requireRoles("MASTER"), async (req, res) => {
  const id = String(req.params.id);
  const [target] = await db.select().from(users).where(eq(users.id, id)).limit(1);
  if (!target) {
    res.status(404).json({ error: "Usuário não encontrado" });
    return;
  }
  if (target.protectedAccount || target.username === "ernestogm") {
    if (req.body?.role !== undefined || req.body?.active === false) {
      res.status(403).json({ error: "A conta MASTER protegida não pode ser rebaixada ou desativada" });
      return;
    }
  }
  const patch: Partial<typeof users.$inferInsert> = { updatedAt: new Date() };
  if (req.body?.role && ["MASTER", "ADMIN", "OPERATOR"].includes(req.body.role)) {
    patch.role = req.body.role;
  }
  if (typeof req.body?.active === "boolean") patch.active = req.body.active;
  const [updated] = await db.update(users).set(patch).where(eq(users.id, id)).returning({
    id: users.id,
    username: users.username,
    role: users.role,
    protectedAccount: users.protectedAccount,
    active: users.active,
  });
  await db.insert(auditLogs).values({
    actorUserId: req.authUser!.id,
    action: "USER_UPDATED",
    entityType: "user",
    entityId: id,
    ipAddress: req.ip,
  });
  res.json({ user: updated });
});

router.get("/admin/logs", requireRoles("MASTER", "ADMIN"), async (req, res) => {
  const page = Math.min(Math.max(Number(req.query.page) || 1, 1), 100000);
  const pageSize = [10, 20, 50, 100].includes(Number(req.query.pageSize))
    ? Number(req.query.pageSize)
    : 20;
  const offset = (page - 1) * pageSize;
  const rows = await db
    .select({
      id: auditLogs.id,
      actorUserId: auditLogs.actorUserId,
      action: auditLogs.action,
      entityType: auditLogs.entityType,
      entityId: auditLogs.entityId,
      createdAt: auditLogs.createdAt,
    })
    .from(auditLogs)
    .orderBy(desc(auditLogs.createdAt))
    .limit(pageSize)
    .offset(offset);
  const [total] = await db.select({ value: count() }).from(auditLogs);
  res.json({ rows, pagination: { page, pageSize, total: total?.value ?? 0 } });
});

export default router;
