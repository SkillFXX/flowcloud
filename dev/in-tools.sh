#!/bin/sh
# Lance un binaire de test dans le conteneur d'outils (utilisé par « go test -exec »).
bin=$1
shift
dir=$(dirname "$bin")
exec docker run --network host --user "$(id -u):$(id -g)" \
	-v "$dir:$dir:ro" -v "$PWD:$PWD:ro" -w "$PWD" \
	-e HOME=/tmp -e TZ=Europe/Paris -e FLOWCLOUD_TEST_DB \
	--rm flowcloud-tools "$bin" "$@"
