# ErnestoNet Portal

ErnestoNet é um backend local em Go/SQLite para operação de clientes, assinaturas e HotSpot no MikroTik hEX E50UG.

## Desenvolvimento

```bash
go test ./backend/...
go run ./backend
pnpm --filter @workspace/ernestonet run build
```

Para desenvolver com o Vite, mantenha `./scripts/run-ernestonet-local.sh` em execução e inicie o frontend em outro terminal com `pnpm --filter @workspace/ernestonet run dev`. O script carrega `.env.local` (ignorado pelo Git) antes de iniciar a API. O Vite encaminha `/api` ao backend em `http://127.0.0.1:8080`; use `ERNESTONET_API_URL` para apontar a outro endereço. Sem o backend, a interface não consegue consultar ou atualizar os dados.

O backend padrão escuta em `:8080`, usa SQLite em `/var/lib/ernestonet/ernestonet.db` e serve o portal estático configurado em `ERNESTONET_STATIC`.

No painel administrativo, a aba **Meios de pagamento** apresenta os adaptadores registrados como cards, permite salvar e testar configurações, habilitar métodos compatíveis e escolher um provedor principal sem reiniciar o serviço. Atualmente, Mercado Pago (PIX) e InfinitePay (checkout hospedado) têm adaptadores; Efí Bank, PagBank e Asaas aparecem como não implementados e não podem ser ativados. O teste do Mercado Pago consulta a API; a InfinitePay não oferece neste fluxo um teste seguro sem criar uma cobrança, então a tela exige validação controlada.

As credenciais são criptografadas no SQLite; configure `PAYMENT_CONFIG_ENCRYPTION_KEY` no ambiente do backend antes de salvar segredos. Cobranças pendentes preservam a configuração original, o provedor, a identificação da configuração e o método para continuarem verificáveis após a troca ou desativação. O modo de múltiplos provedores está desabilitado. Para adicionar um gateway, implemente e registre um adaptador seguindo `payment.Provider`; não há configuração genérica por URL nem ativação de gateways sem integração real.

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
