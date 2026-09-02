# Chirpy

Chirpy is a simple RESTful HTTP API for a social media-style platform built with Go. Users can create accounts, log in, create and delete chirps, manage authentication with JWT and refresh tokens, and filter chirps by author.

## Why Chirpy?

Chirpy is a practical backend project for learning how to build a production-style HTTP server in Go. It demonstrates REST APIs, PostgreSQL, SQLC, database migrations, authentication, authorization, and webhooks.

## Installation & Running

### Prerequisites

* Go 1.22+
* PostgreSQL
* Goose
* SQLC

### Run

Clone the repository and install dependencies:

```bash
git clone <your-repository-url>
cd Chirpy
go mod download
```

Set the required environment variables for your database and JWT secret, then run the server:

```bash
go run .
```

The API will be available at:

```text
http://localhost:8080
```

