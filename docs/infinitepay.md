# Provedores de pagamento

## Configuração pelo administrador

Abra **Administrador → Meios de pagamento**, escolha um adaptador e preencha os campos solicitados. O provedor selecionado passa a receber as novas cobranças. Pagamentos pendentes preservam uma cópia criptografada das configurações usadas ao criá-los, então a troca do provedor não muda sua verificação.

Antes de salvar, configure no ambiente do backend uma chave AES de 32 bytes codificada em Base64:

```sh
openssl rand -base64 32
```

Copie a saída para a variável persistente do backend. Mantenha o valor em segredo e preserve-o em backup protegido; sem a mesma chave, não será possível ler configurações nem verificar pagamentos pendentes após restaurações. Não salve essa chave no frontend ou no SQLite.

## Mercado Pago PIX

Informe o Access Token privado da conta. Ao salvar, o backend valida o token na API do Mercado Pago. O adaptador cria a cobrança PIX e consulta a API antes de liberar: exige status `approved`, ID/referência externa, valor em centavos e moeda BRL correspondentes. O QR e o copia-e-cola são exibidos ao cliente.

Tokens antigos podem continuar sendo fornecidos pelo ambiente do backend:

- `PAYMENT_PROVIDER=mercadopago`
- `MERCADOPAGO_ACCESS_TOKEN=<token privado de produção>`

O e-mail cadastrado é enviado como dado do pagador. Quando há configuração administrativa salva, ela tem precedência sobre as variáveis antigas. Segredos configurados pelo painel são criptografados com AES-GCM no SQLite; as APIs administrativas nunca devolvem seu valor.

## InfinitePay

Informe a InfiniteTag (com ou sem `$`) e a URL pública HTTPS deste portal. Habilite também o checkout integrado na conta InfinitePay. A API key `inchk_...` é opcional para criar links, mas necessária para aplicar opções específicas do checkout. Com a chave, o backend a envia somente no header `X-Api-Key` e omite `handle` do payload de criação; a InfiniteTag permanece configurada porque é exigida na consulta `payment_check`.

O link é criado em `POST https://api.checkout.infinitepay.io/links`, com `order_nsu`, item em centavos, `redirect_url` e `webhook_url` (`/api/webhooks/infinitepay`). Com API key, o payload também configura `single_payment` e `payment_methods_enabled`. O cartão permanece sempre habilitado; o administrador pode habilitar ou desabilitar PIX no painel. O cliente usa o checkout hospedado da InfinitePay, que retorna ao portal com `order_nsu`, `slug`, `transaction_nsu` e `capture_method`.

O webhook InfinitePay não possui assinatura. O endpoint não confia no corpo nem em um campo `paid`: usa `order_nsu` para localizar uma cobrança ErnestoNet e consulta `POST /payment_check` com `handle`, `order_nsu`, `transaction_nsu` e `slug`. Só libera se a resposta oficial confirmar `success` e `paid`, e se a referência, o valor original e a moeda corresponderem à cobrança. `paid_amount` pode incluir taxas e não substitui o valor original. O `capture_method` confirmado pela API é salvo como método da transação. O retorno do navegador usa a mesma verificação server-side; nunca é tratado como prova.

A InfinitePay não fornece o mesmo QR PIX integrado do Mercado Pago neste fluxo; o cliente é enviado para o checkout hospedado. A documentação não oferece sandbox: o botão oficial “Testar API” cria um link real. O teste deste painel valida apenas a configuração local, sem criar cobranças e sem declarar conexão externa confirmada. Faça uma cobrança real controlada de pelo menos R$ 1,00 para validar a conta, o checkout, o webhook público HTTPS e o RouterOS.

## Outros meios

Adaptadores disponíveis aparecem na lista do painel. Um novo gateway precisa de implementação em `backend/internal/payment` com `payment.Register(Definition, Factory)`, configuração tipada, `CreateCharge`, `Verify` consultando o endpoint oficial e `CheckCredentials`. A resposta verificada deve incluir referência, valor e moeda quando o provedor as oferece; o contrato comum compara referência e valor antes de ativar RouterOS. Não basta preencher uma URL arbitrária ou confiar em webhook/callback do browser.

## Liberação e pendências de produção

- Após a consulta aprovada, o backend ainda exige que o MikroTik confirme a liberação.
- O preço deve estar configurado e ser maior que zero; InfinitePay exige no mínimo R$ 1,00.
- Testes automatizados usam simuladores HTTP; antes da produção faça cobrança de valor controlado e teste o retorno em domínio HTTPS público e no RouterOS real.
- Cobranças pendentes preservam uma cópia criptografada da configuração original do provedor.
