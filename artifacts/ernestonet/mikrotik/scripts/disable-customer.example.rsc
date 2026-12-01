# Bloqueia a conta e encerra todas as sessoes ativas daquele usuario.
:local customerLogin "TROQUE_POR_LOGIN"
:if ($customerLogin = "TROQUE_POR_LOGIN") do={ :error "Edite customerLogin antes de executar." }

:local userEntry [/ip hotspot user find where name=$customerLogin]
:if ([:len $userEntry] = 0) do={ :error "Usuario nao encontrado." }
/ip hotspot user disable $userEntry
/ip hotspot active remove [find where user=$customerLogin]
:put ("Usuario bloqueado: " . $customerLogin)
