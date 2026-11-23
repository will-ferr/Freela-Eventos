#!/bin/sh
# Backup do WorkEvent: banco (pg_dump, formato custom) + fotos de perfil.
# Executado pelo serviço "backup" a cada BACKUP_INTERVAL_SECONDS e sob demanda:
#   docker compose -f docker-compose.yml -f docker-compose.prod.yml exec backup /usr/local/bin/backup-now
set -eu

ts=$(date -u +%Y%m%dT%H%M%SZ)
db="/backups/workevent-db-$ts.dump"
files="/backups/workevent-uploads-$ts.tar.gz"

# Grava em .partial e renomeia: um backup interrompido nunca parece válido.
pg_dump -h postgres -U "$POSTGRES_USER" -d "$POSTGRES_DB" --format=custom --compress=6 --file="$db.partial"
mv "$db.partial" "$db"

if [ -d /data/uploads ]; then
  tar -czf "$files.partial" -C /data uploads
  mv "$files.partial" "$files"
fi

# Retenção
find /backups -name 'workevent-*' -type f -mtime +"${BACKUP_RETENTION_DAYS:-14}" -delete

echo "backup concluído: $db"
