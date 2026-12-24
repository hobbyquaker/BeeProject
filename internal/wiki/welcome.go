package wiki

// The page a new wiki starts with. The server does not know the language of its readers, so it
// speaks both of the application's.
const (
	welcomePath  = "willkommen"
	welcomeTitle = "Willkommen"
	welcomeText  = `Das ist euer Wiki: ein Platz für alles, was man sonst sucht. Zum Beispiel

- Geräte und ihre Anleitungen
- Verträge, Zählerstände und Ansprechpartner
- Rezepte
- alles rund ums Haus: Farben, Maße, wo welche Leitung liegt

Jede Seite kann Unterseiten haben. Bilder lassen sich einfach in den Text ziehen. Und es geht nichts verloren: Jede
Änderung steht im Verlauf der Seite und lässt sich zurückholen.

Diese Seite könnt ihr ändern oder löschen.

---

*This is your wiki: a place for everything one keeps looking for. Pages can have pages below them, images can be
dragged into the text, and nothing gets lost: every change is in the page's history and can be brought back. Feel free to
change or delete this page.*`
)
