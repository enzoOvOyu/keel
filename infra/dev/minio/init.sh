#!/bin/sh
set -eu
export AWS_EC2_METADATA_DISABLED=true
until aws --endpoint-url http://minio:9000 s3api list-buckets >/dev/null 2>&1; do sleep 2; done
if ! aws --endpoint-url http://minio:9000 s3api head-bucket --bucket "$MINIO_BUCKET" >/dev/null 2>&1; then
  aws --endpoint-url http://minio:9000 s3api create-bucket --bucket "$MINIO_BUCKET"
fi
printf 'keel-v2 bucket bootstrap complete\n'
