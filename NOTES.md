# v1.0.0 - 28/12/2026_11:00 - Rigenerata la VPS2

## 1 - Creazione del template rootPG

- Il log conferma che la **rigenerazione della VPS2** e il **provisioning di rootPG** sono completati senza errori.
- **GitHub/amorepi/rootPG**: Reset eseguito (e0a1b61), 50 file committati senza residui temporanei, tag v1.0.0 creato e allineato.
- **Infrastruttura** (VPS2 72.61.153.186): **Swap**, **UFW**, **Nginx** con **certificati SSL** validi e **PostgreSQL 17** installati e avviati.
- **Backend & DB**: **rootPG-bin.service** è active (running) sulla porta 8080, con drop-in **secrets.conf** blindato e tabella **users** creata pulita sia in locale che in remoto (id: 1, admin, pathphoto vuota ma NOT NULL).

## 2 - Piano di Collaudo Finale su https://pg.ingamore.org

- **Accesso e Console Browser**   **==VERIFICA OK==**
  - entra con **piero@ingamore.it**
  - apri gli strumenti sviluppatori (**Cmd + Option + I** -> Console)
  - verifica che non compaiano **errori di rete** o **MIME**
- **Aggiornamento Combinato (Dati + Foto)**   **==VERIFICA OK==**
  - su **/profile**, modifica il cognome (es. **amore1**)
  - seleziona un'immagine **.jpg**, **.png** o **.webp** (< 2 MB)
  - verifica l'anteprima istantanea nel cerchio
  - clicca **Salva Modifiche**:
    - verifica il ritorno automatico alla **homepage** (/)
    - il **cognome** aggiornato
    - la **nuova foto** visibile nella navbar in alto a destra
- **Sostituzione e Pulizia su Disco (VPS)**   **==VERIFICA FALLITA !!!==**
  - Ritorna su **/profile** e carica una seconda foto diversa
  - Controlla sulla VPS che in **/var/www/rootPG/html/img/** esista un solo file **u_000001_timestamp.ext** (il vecchio deve essere stato rimosso)
- **Rimozione Foto e Ripristino Template**   **==VERIFICA OK==**
  - Clicca **Rimuovi Foto** e riporta il cognome ad **amore**
  - Verifica che riappaia **/img/User.png** e che su **/var/www/rootPG/html/img/** non restino file **u_*.**
- **Controllo Dashboard Admin**   **==VERIFICA OK==**
  - Visita **/dashboard/users** e **/dashboard/health** per confermare che tutti i pannelli di amministrazione rispondano correttamente con i nuovi dati.
