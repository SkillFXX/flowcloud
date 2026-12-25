"""Crée les comptes et quelques exemples sur une instance d'essai neuve (conteneur flowcloud-demo).

Les mots de passe sont générés au hasard et notés dans dev/comptes-essai.local (ignoré par git).
"""
import http.cookiejar
import json
import os
import secrets
import subprocess
import time
import urllib.request

BASE = "http://127.0.0.1:8090"
NOTES = "dev/comptes-essai.local"
opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))


def call(method, path, body=None):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(BASE + "/api" + path, data=data, method=method, headers={"X-FlowCloud": "1"})
    with opener.open(req) as res:
        raw = res.read()
        return json.loads(raw) if res.headers.get_content_type() == "application/json" else raw


if call("GET", "/status")["configured"]:
    print("Instance déjà initialisée, rien à faire.")
    raise SystemExit

accounts = {"essai": secrets.token_urlsafe(12), "ami": secrets.token_urlsafe(12)}
with open(NOTES, "w") as f:
    f.write("# Comptes de l'instance d'essai uniquement\n")
    for name, password in accounts.items():
        f.write(f"{name}  /  {password}\n")
os.chmod(NOTES, 0o600)

call("POST", "/setup", {"email": "essai@exemple.fr", "name": "Essai", "password": accounts["essai"]})
call("POST", "/users", {"email": "ami@exemple.fr", "name": "Ami", "password": accounts["ami"]})

spaces = {s["name"]: s["id"] for s in call("GET", "/spaces")}
group = call("POST", "/groups", {"name": "Projet asso"})["id"]
for user in ("essai", "ami"):
    call("PUT", f"/groups/{group}/members", {"username": user})
mine = spaces["Mes fichiers"]
call("POST", f"/spaces/{mine}/folders", {"path": "Papiers"})
call("POST", f"/spaces/{mine}/documents", {"path": "Compte rendu.docx"})
call("POST", f"/spaces/{mine}/documents", {"path": "Budget.xlsx"})
call("POST", f"/spaces/{mine}/folders", {"path": "Projet asso"})
call("POST", f"/spaces/{mine}/documents", {"path": "Projet asso/Présentation.pptx"})
call("POST", f"/spaces/{mine}/shares", {"path": "Projet asso", "group": "Projet asso", "canWrite": True})

# Un « scan » pour la recherche avec OCR, fait avec les outils du conteneur.
script = r"""
set -e
cd /app/data-demo
text() { ffmpeg -v error -y -f lavfi -i "color=$3:s=$4" -vf "drawtext=text='$1':fontsize=$5:fontcolor=$6:x=(w-tw)/2:y=(h-th)/2" -frames:v 1 "$2"; }
text 'Facture electricite numero 48213' files/essai/Papiers/scan-0001.png white 1600x500 64 black
"""
subprocess.run(["docker", "exec", "flowcloud-demo", "sh", "-c", script], check=True)
time.sleep(1)
call("POST", "/rescan")
print("Instance d'essai prête. Comptes dans", NOTES)
