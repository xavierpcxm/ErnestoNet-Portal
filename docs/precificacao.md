# Preço dos planos

O administrador altera o preço na seção **Planos** do painel. O valor é guardado em centavos no SQLite local e usado nas próximas cobranças.

Cobranças existentes mantêm o valor original registrado em `payments.amount_cents`; alterar o plano não altera retroativamente os valores pagos ou pendentes.

O preço inicial do plano é zero por segurança. Configure-o no painel antes de habilitar a venda do plano.
