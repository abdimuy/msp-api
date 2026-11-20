#!/usr/bin/env python3
"""E-VIS-026 · versión dev (Mac) de visitas-p1-prod-blobs.ps1. SOLO LECTURA.

Misma lógica que el .ps1 de producción, para correrla contra la base de dev y
probar la clasificación con controles (no hay PowerShell en la Mac). Lee la
salida de visitas-p1-prod-blobs.sql y los blobs; escribe en --dir los mismos
tres archivos que el .ps1. No toca la base.

    python3 -I visitas-p1-dev-blobs.py --filas FILAS.out --dir SALIDA/
"""

import argparse
import itertools
import os
import re

AVISO = ("el janitor borra intentos cerrados a los 7 dias y todos a los 90 "
         "(janitor.go:14-31, :408-416): lo anterior ya no se ve")
INCOMPLETAS = {"SIN_CIERRE", "CERO_BYTES", "SIN_ARCHIVO", "SIN_BLOB_TRUNCADA", "JSON_TRUNCADO"}


def leer_registros(ruta):
    registros, actual = [], None
    with open(ruta, encoding="utf-8", errors="replace") as fh:
        for linea in fh:
            linea = linea.rstrip("\r\n")
            if linea.startswith(("SQLSTATE", "Statement failed")):
                raise SystemExit(f"la consulta fallo: {linea}")
            m = re.match(r"^([A-Z_]+)\s+(.*)$", linea)
            if not m:
                continue
            nombre, valor = m.group(1), m.group(2).strip()
            if valor == "<null>":
                valor = None
            if nombre == "INTENTO":
                actual = {}
                registros.append(actual)
            if actual is not None:
                actual[nombre] = valor
    return registros


def campo(texto, llave):
    if texto is None:
        return None
    m = re.search(re.escape(llave) + r'\\?"\s*:\s*(?:\\?"([^"\\]*)|([^,}\s"\\]+))', texto)
    if not m:
        return None
    return (m.group(1) if m.group(1) is not None else m.group(2)).strip()


def clasificar(r):
    ct = r.get("CT")
    boundary = None
    if ct:
        m = re.search(r'boundary="?([^";]+)"?', ct)
        boundary = m.group(1) if m else None
    es_multipart = bool(ct) and ct.startswith("multipart/")
    ruta_blob = r.get("BLOB_RUTA")
    if ruta_blob is None:
        return ("SIN_BLOB_TRUNCADA" if es_multipart else "JSON_TRUNCADO"), None, None
    if not os.path.exists(ruta_blob):
        return "SIN_ARCHIVO", None, None
    tam = os.path.getsize(ruta_blob)
    if tam == 0:
        return "CERO_BYTES", 0, None
    if not es_multipart or boundary is None:
        return "BLOB_NO_MULTIPART", tam, None
    with open(ruta_blob, "rb") as fh:
        fh.seek(max(0, tam - 512))
        cola = fh.read(512).decode("utf-8", errors="replace")
        fh.seek(0)
        cabeza = fh.read(min(tam, 4 * 1024 * 1024)).decode("utf-8", errors="replace")
    clase = "COMPLETO" if ("--" + boundary + "--") in cola else "SIN_CIERRE"
    m = re.search(r'(?s)name="datos"[^\r\n]*\r\n(?:[^\r\n]+\r\n)*\r\n(.*?)(?:\r\n--' + re.escape(boundary) + "|$)", cabeza)
    return clase, tam, (m.group(1) if m else None)


def base_de(ruta):
    if ruta.startswith("/v2/cobranza/pagos"):
        return "pagos"
    if ruta == "/v2/ventas":
        return "ventas"
    if ruta.startswith("/v2/ventas"):
        return "ventas-sub"
    if ruta.startswith("/v2/visitas"):
        return "visitas"
    return "otra"


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--filas", required=True)
    ap.add_argument("--dir", required=True)
    a = ap.parse_args()
    registros = leer_registros(a.filas)
    filas = []
    for r in registros:
        nota = ""
        try:
            clase, tam, datos = clasificar(r)
        except OSError as e:
            clase, tam, datos, nota = "ERROR_AL_LEER", None, None, str(e)
        base = base_de(r.get("RUTA") or "")
        fuente = datos
        if fuente is None:
            fuente = " ".join(x or "" for x in (r.get("FRAG_IMPORTE"), r.get("FRAG_CLIENTE"),
                                                 r.get("FRAG_CARGO"), r.get("FRAG_COBRADOR"), r.get("FRAG_FECHA")))
        importe, cliente = campo(fuente, "importe"), campo(fuente, "cliente_id")
        cargo, cobrador, fecha = campo(fuente, "cargo_docto_cc_id"), campo(fuente, "cobrador"), campo(fuente, "fecha_hora_pago")
        if base == "ventas":
            fecha = campo(fuente, "fecha_venta")
            m = re.search(r'"cliente"\s*:\s*\{[^}]*"nombre"\s*:\s*"([^"]*)"', fuente or "")
            if m:
                cliente = m.group(1)
        res = r.get("RESUMEN_TXT")
        if importe is None:
            importe = campo(res, "monto")
        if cliente is None:
            cliente = campo(res, "titulo") if base == "ventas" else campo(res, "cliente_id")
        if cobrador is None and base == "pagos":
            cobrador = campo(res, "titulo")
        filas.append(dict(Base=base, Intento=r.get("INTENTO"), Llave=r.get("LLAVE"), Recibida=r.get("RECIBIDA") or "",
                          Estado=r.get("ESTADO"), Http=r.get("HTTP"), Clase=clase, Bytes=tam,
                          EnNegocio=r.get("EN_NEGOCIO"), EnMicrosip=r.get("EN_MICROSIP"), Importe=importe,
                          Cliente=cliente, Cargo=cargo, Cobrador=cobrador, Fecha=fecha, Nota=nota))

    sal = [AVISO, f"FILAS_LEIDAS {len(registros)}", "BASE | CLASE | EN_NEGOCIO | EN_MICROSIP | ESTADO | FILAS"]
    clave = lambda f: (f["Base"], f["Clase"], f["EnNegocio"] or "", f["EnMicrosip"] or "", f["Estado"] or "")
    for k, grupo in itertools.groupby(sorted(filas, key=clave), key=clave):
        sal.append(" | ".join(k) + f" | {len(list(grupo))}")
    errores = [f for f in filas if f["Clase"] == "ERROR_AL_LEER"]
    sal.append(f"ERRORES_AL_LEER {len(errores)}")
    sal += [f"  {e['Intento']}: {e['Nota']}" for e in errores]
    lista = [f for f in filas if f["Base"] in ("pagos", "ventas") and f["EnNegocio"] != "S" and f["Clase"] in INCOMPLETAS]
    sal.append(f"PAGOS_Y_VENTAS_INCOMPLETOS_SIN_LLEGAR {len(lista)}")
    with open(os.path.join(a.dir, "visitas-p1-prod-blobs.out"), "w", encoding="utf-8") as fh:
        fh.write("\n".join(sal) + "\n")

    p = ["*** DATOS PERSONALES: no versionar, no pegar en evidencia. Solo para recuperar pagos con la nota fisica. ***",
         AVISO, "BASE | RECIBIDA | INTENTO | LLAVE | ESTADO | HTTP | CLASE | BYTES | FECHA_DEL_TELEFONO | CLIENTE | CARGO | COBRADOR | IMPORTE"]
    for f in sorted(lista, key=lambda f: f["Recibida"]):
        p.append(" | ".join(str(f[k]) if f[k] is not None else "" for k in
                            ("Base", "Recibida", "Intento", "Llave", "Estado", "Http", "Clase", "Bytes", "Fecha",
                             "Cliente", "Cargo", "Cobrador")) + " | " + (f["Importe"] or "no legible"))
    p.append("==== nombre del cliente, folio del cargo y posibles capturas del mismo importe (salida de isql a continuacion) ====")
    with open(os.path.join(a.dir, "visitas-p1-prod-pagos-perdidos.out"), "w", encoding="utf-8") as fh:
        fh.write("\n".join(p) + "\n")

    q = ["-- Generado por visitas-p1-dev-blobs.py. SOLO LECTURA.",
         "SET TRANSACTION READ ONLY ISOLATION LEVEL READ COMMITTED;", "SET LIST ON;"]
    for f in (x for x in lista if x["Base"] == "pagos"):
        cli = int(f["Cliente"]) if f["Cliente"] and re.fullmatch(r"\d+", f["Cliente"]) else -1
        car = int(f["Cargo"]) if f["Cargo"] and re.fullmatch(r"\d+", f["Cargo"]) else -1
        imp = f["Importe"] if f["Importe"] and re.fullmatch(r"\d+(\.\d+)?", f["Importe"]) else "NULL"
        m = re.match(r"^(\d{4}-\d{2}-\d{2})", f["Fecha"] or "") or re.match(r"^(\d{4}-\d{2}-\d{2})", f["Recibida"])
        dia = f"DATE '{m.group(1)}'" if m else "NULL"
        intento = re.sub(r"[^0-9a-fA-F-]", "", f["Intento"] or "")
        q.append(f"""SELECT '{intento}' AS INTENTO, {cli} AS CLIENTE_ID,
  (SELECT FIRST 1 c.NOMBRE FROM CLIENTES c WHERE c.CLIENTE_ID = {cli}) AS CLIENTE,
  {car} AS CARGO_DOCTO_CC_ID,
  (SELECT FIRST 1 d.FOLIO FROM DOCTOS_CC d WHERE d.DOCTO_CC_ID = {car}) AS FOLIO_CARGO,
  CAST({imp} AS NUMERIC(18,2)) AS IMPORTE,
  (SELECT COUNT(*) FROM MSP_PAGOS_RECIBIDOS p WHERE p.CARGO_DOCTO_CC_ID = {car} AND p.IMPORTE = {imp}
     AND p.FECHA >= DATEADD(-7 DAY TO {dia}) AND p.FECHA < DATEADD(31 DAY TO {dia})) AS MSP_MISMO_CARGO_E_IMPORTE,
  (SELECT COUNT(*) FROM MSP_PAGOS_RECIBIDOS p WHERE p.CLIENTE_ID = {cli} AND p.IMPORTE = {imp}
     AND p.FECHA >= DATEADD(-7 DAY TO {dia}) AND p.FECHA < DATEADD(31 DAY TO {dia})) AS MSP_MISMO_CLIENTE_E_IMPORTE,
  (SELECT COUNT(*) FROM IMPORTES_DOCTOS_CC i WHERE i.DOCTO_CC_ACR_ID = {car} AND i.IMPORTE = {imp}
     AND i.TIPO_IMPTE = 'R' AND i.CANCELADO = 'N'
     AND i.FECHA >= DATEADD(-7 DAY TO {dia}) AND i.FECHA < DATEADD(31 DAY TO {dia})) AS MICROSIP_MISMO_CARGO_E_IMPORTE,
  (SELECT COUNT(*) FROM IMPORTES_DOCTOS_CC i JOIN DOCTOS_CC d ON d.DOCTO_CC_ID = i.DOCTO_CC_ID
     WHERE d.CLIENTE_ID = {cli} AND i.IMPORTE = {imp} AND i.TIPO_IMPTE = 'R' AND i.CANCELADO = 'N'
     AND i.FECHA >= DATEADD(-7 DAY TO {dia}) AND i.FECHA < DATEADD(31 DAY TO {dia})) AS MICROSIP_MISMO_CLIENTE_E_IMPORTE
FROM RDB$DATABASE;""")
    q.append("COMMIT;")
    with open(os.path.join(a.dir, "visitas-p1-prod-pagos-perdidos-gen.sql"), "w", encoding="utf-8") as fh:
        fh.write("\n".join(q) + "\n")


if __name__ == "__main__":
    main()
