# Provedores de pagamento

## Mercado Pago PIX

O adaptador integrado cria cobranças PIX no endpoint oficial de pagamentos, recebe o QR copia-e-cola/imagem e consulta a cobrança diretamente no provedor. A liberação só ocorre quando a consulta confirmar status `approved`, referência externa, valor e moeda BRL, e o RouterOS confirmar a ativação do usuário.

Configure no ambiente privado do backend:

- `PAYMENT_PROVIDER=mercadopago`
- `MERCADOPAGO_ACCESS_TOKEN=<token privado de produção>`

O e-mail é solicitado no cadastro e enviado ao Mercado Pago como dado do pagador. A interface nunca recebe o access token.

## Como adicionar outro provedor

Os meios de pagamento implementam `backend/internal/payment.Provider`:

- `CreatePIX(ctx, intent)` cria a cobrança e retorna referência do provedor, QR copia-e-cola e imagem Base64.
- `Verify(ctx, reference)` consulta a API oficial e retorna referência, status, valor em centavos, moeda e referência externa local.

Registre uma factory com `payment.Register("nome", factory)` e selecione-a com `PAYMENT_PROVIDER=nome`. A confirmação comum valida referência externa, valor e moeda antes de ativar a assinatura e pedir ao RouterOS para liberar o HotSpot.

Não trate webhook não autenticado, callback do browser ou resposta do próprio cliente como prova de pagamento. Adaptadores novos precisam validar a transação pela API autenticada do provedor, suportar idempotência e ter testes para valor/moeda/referência e estados não pagos.

## InfinitePay e demais

InfinitePay ainda não tem adaptador implementado. Não selecione `PAYMENT_PROVIDER=infinitepay` até que o adaptador seja desenvolvido e verificado contra a documentação/credenciais oficiais da conta. O mesmo vale para outros provedores. A arquitetura reduz o trabalho para integrar novos meios, mas não significa que todos já estejam ativos.

## Prontidão

- Mercado Pago PIX: adaptador implementado e coberto com testes HTTP simulados; falta configurar credencial real e executar transações reais.
- InfinitePay: adaptador pendente; precisa da documentação atual da API e credenciais.
- MikroTik: ativação integrada com REST HTTPS, mas requer usuário HotSpot pré-criado no cadastro e validação no roteador real.
- Codespace: não realiza pagamento nem altera roteador real.
