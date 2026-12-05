:local usbDisk "/usb1"
:local backupDir "$usbDisk/ernestonet-backup"
:execute script=":if ([:len [/file/find name=$backupDir]] = 0) do={/file/mkdir $backupDir}"
:local stamp [/system/clock/get date]
:local dbFile "nand/ernestonet/env/var/lib/ernestonet/ernestonet.db"
/export file="$backupDir/routeros-$stamp"
/file/copy $dbFile destination="$backupDir/ernestonet-$stamp.db"
