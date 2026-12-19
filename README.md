# Negociant

Negociant is a web app for a wine merchant. After a tasting at a producer or a supplier, you upload the files from the visit. These files are business cards, price lists, tasting notes and photos of bottles.

The app reads each file with a language model. It finds the contacts, the products and the tasting notes, and shows them to you for review. When you accept them, the app saves the products and tastings in its database. It saves the contacts in Google Contacts.

## How it is made

The app is a Go server that renders HTML. It uses SQLite for data, htmx for page updates, and the Mistral API for the language model. `AGENTS.md` gives the rules for the code.

An AI wrote most of the code in this repository. A person directed the work and reviewed the result.

## Run the app

1. Put the values for `MISTRAL_API_KEY`, `LLM_MODELS`, `GOOGLE_CREDENTIALS_PATH` and `GOOGLE_TOKEN_PATH` in a `.env` file.
2. Apply the database migrations with `make db-up`. This step needs goose.
3. Start the server with `air`.
