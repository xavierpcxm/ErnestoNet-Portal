# Backup e restauração

O pendrive é exclusivo para backup. O sistema continua funcionando sem ele.

## Backup

Copie periodicamente o arquivo SQLite completo quando o backend estiver parado ou use o script de snapshot compatível com SQLite.

```sh
sh backup/backup.sh
```

No container, `ERNESTONET_DB` controla o banco e `BACKUP_DEST` controla o destino.

As configurações de pagamento ficam criptografadas no SQLite. Preserve `PAYMENT_CONFIG_ENCRYPTION_KEY` separadamente em um gerenciador de segredos ou backup protegido; sem a mesma chave, os provedores e pagamentos pendentes não poderão ser descriptografados após a restauração. Não copie uma chave em texto puro para um pendrive sem proteção.

## Restauração

Pare o backend, preserve o banco atual e restaure um arquivo validado:

```sh
sh backup/restore.sh /run/media/usb1/ernestonet-backup/arquivo.db
```

Depois, valide a integridade:

```sh
sqlite3 "$ERNESTONET_DB" "PRAGMA integrity_check;"
```
