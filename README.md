# ErnestoNet Portal

ErnestoNet é um backend local em Go/SQLite para operação de clientes, assinaturas e HotSpot no MikroTik hEX E50UG.

## Desenvolvimento

```bash
go test ./backend/...
go run ./backend
pnpm --filter @workspace/ernestonet run build
```

Para desenvolver com o Vite, mantenha `go run ./backend` em execução e inicie o frontend em outro terminal com `pnpm --filter @workspace/ernestonet run dev`. O Vite encaminha `/api` ao backend em `http://127.0.0.1:8080`; use `ERNESTONET_API_URL` para apontar a outro endereço. Sem o backend, a interface não consegue consultar ou atualizar os dados.

O backend padrão escuta em `:8080`, usa SQLite em `/var/lib/ernestonet/ernestonet.db` e serve o portal estático configurado em `ERNESTONET_STATIC`.

## Hardware

- A imagem de container é compilada para `linux/arm64`.
- A arquitetura não é alterada no roteador por este projeto.
- SQLite fica em um volume persistente dentro da NAND do container.
- O pendrive não participa da execução normal e é apenas destino de backup.
- Docker/Registry/RouterOS não são executados localmente sem o container real.

Consulte `docs/instalacao.md`, `docs/infinitepay.md` e `docs/backup-restauracao.md`.

## APIs principais

- `GET /api/health`
- `GET /api/plans`
- `POST /api/auth/register`
- `POST /api/auth/login`
- `GET /api/auth/me`
- `POST /api/payments/create`
- `POST /api/payments/confirm`
- `POST /api/subscriptions/expire`
- `POST /api/admin/login`
- `GET /api/admin/dashboard`
