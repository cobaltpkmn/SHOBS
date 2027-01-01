[English](README.md)

# SHOBS

Panneau de shiny hunting (« shasse ») pour OBS, sous Windows : il détecte les rencontres sur une ou plusieurs consoles, tient les compteurs et affiche le Pokémon, le décor et les statistiques dans tes scènes.

Le panneau est en anglais au départ : onglet **Settings > SHOBS language** pour passer en français.

## Installer

1. Télécharge **[SHOBS.zip](https://github.com/cobaltpkmn/SHOBS/releases/latest/download/SHOBS.zip)** et décompresse-le dans un endroit fixe, par exemple `Documents\SHOBS`. Pas dans Program Files.
2. Dans OBS : **Outils > Paramètres du serveur WebSocket**, coche « Activer le serveur WebSocket ».
3. **Outils > Scripts > +** : choisis `SHOBS.lua`. L'adresse du panneau s'affiche à droite, copie-la.
4. **Docks > Docks de navigateur personnalisés** : nom `SHOBS`, colle l'adresse, puis Appliquer.

SHOBS démarre et se ferme ensuite avec OBS. Le programme n'est pas signé auprès de Microsoft : Windows peut afficher un avertissement au premier lancement.

## Mettre à jour

Un bandeau s'affiche dans le panneau quand une nouvelle version sort. Un clic sur **Mettre à jour**, et elle s'installe au prochain démarrage d'OBS. Les shasses, compteurs et images sont dans `%APPDATA%\SHOBS` et ne sont pas touchés.

## Ce qu'il fait

- Compte les rencontres par reconnaissance d'image, sur plusieurs consoles à la fois, ensemble ou séparément.
- Crée les sources dans OBS : Pokémon, décor, compteur, date, statistiques, zone de rencontres.
- Bouton ✨ Shiny : arrête la shasse et passe sur la scène de la bonne console.
- Groupes, raccourcis clavier et Stream Deck.

Le mode d'emploi complet est dans [LISEZMOI.txt](LISEZMOI.txt).

## Vie privée

SHOBS fonctionne sur ton ordinateur et n'envoie aucune donnée. Il se connecte à GitHub pour télécharger les sprites affichés et chercher les mises à jour. Chaque mise à jour est signée, et refusée si la signature ou un fichier ne correspond pas.

## Crédits

- Données (taux de rencontre, noms, sprites des Pokémon) : [PokeAPI](https://github.com/PokeAPI).
- Sprites des décors : extraits par Sunday-Domeko.
- Vibe codé : le code a été écrit avec Claude (Anthropic), à partir des demandes de CobaltPkmn.
- Inspirations : Pokémon Encounter Calculator (Angeflo), Auto Shiny Counter et Encounty (ZSleyer).
- Pokémon, ses noms et ses graphismes appartiennent à Nintendo, Creatures Inc., GAME FREAK et The Pokémon Company. Projet de fan, sans lien avec eux.
