# ErnestoNet RouterOS v7
# Ajuste o nome do perfil HotSpot antes de importar.
:local htmlProfileName "hsprof1"
:local htmlProfileId [/ip hotspot profile find where name=$htmlProfileName]
:if ([:len $htmlProfileId] = 0) do={
    :error ("Perfil HotSpot nao encontrado: " . $htmlProfileName)
}

:local customerProfileName "ErnestoNet-30d"
:local customerProfileId [/ip hotspot user profile find where name=$customerProfileName]
:if ([:len $customerProfileId] = 0) do={
    /ip hotspot user profile add name=$customerProfileName shared-users=3 idle-timeout=5m keepalive-timeout=2m
} else={
    /ip hotspot user profile set $customerProfileId shared-users=3 idle-timeout=5m keepalive-timeout=2m
}

# Preserva autenticacao CHAP; requer hotspot/md5.js no diretorio do portal.
/ip hotspot profile set $htmlProfileId html-directory=ernestonet login-by=http-chap

:put "Perfil ErnestoNet-30d pronto: ate 3 sessoes simultaneas por usuario."
:put "Portal configurado. Confirme o caminho HTML e teste login/logout."
