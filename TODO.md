

opencloud ist ein fork owncloud infinity scale. nicht alle ocis tools funktionieren dort. 
siehe nachbar repositoriy ../opencloud/


CLASSES soll ein aufgaben publish - einreiche system werden.

ein dozent legt einen ordner an innerhalb der opencloud.
dort speichert er aufgaben für die schüler
und eine CLASS.md datei, die kennungen aller schüler erhält, je schüler eine kennung je zeile

im contextmenü erhält er die option: "share with class"

clickt er darauf, dupliziert das classes-modul den ordner je schüler aus der CLASS.md, aber ohne CLASS.md
die erzeugten kopien werden als unterordner angelegt und werden als beschreibbare ordner per link mit ablaufdatum 1 tag geteilt,
die erzeugten links und passwörer werden in SHARES.md neben die CLASS.md abgelegt. in der shares sehen schülerkennung:link:password


zur diskussion:

 besser wäre ein classesportal, das diese SHARES.md als mini-db verwaltet.  o.g. prozess meldet über eine API als master/schreibberechtigter diese links ein,   der schüler sieht auf dem portal eine liste aktueller links (quasi seine aufgabenliste) und kann per click in den ordner gelangen.

da die links alle hashartiege bestandteile haben, wird die auch kein anderer wissen. das passwort kann dann sogar entfallen, da nur der schüler den link kennt.  für den zugang zur classesportal liste benötigt er ein login(seine kennung) und passwort.





