package main

import (
    "database/sql"
    "encoding/json"
    "fmt"
    "log"
    "net/http"
    "os"
    "strings"
    "sync/atomic"
	"time"
	"errors"

    "github.com/joho/godotenv"
    _ "github.com/lib/pq"
	"github.com/InfiniteGosi/Chirpy/internal/database"
	"github.com/google/uuid"
)


type ApiConfig struct {
	fileserverHits atomic.Int32
	db *database.Queries
	platform string
}

func replaceProfanes(text string) string {
	words := strings.Split(text, " ")

	profanes := map[string]struct{}{
		"kerfuffle": {},
		"fornax":    {},
		"sharbert":  {},
	}

	for i, word := range words {
		word = strings.ToLower(word)

		if _, ok := profanes[word]; ok {
			words[i] = strings.Repeat("*", 4)
		}
	}

	return strings.Join(words, " ")
}

func respondWithError(w http.ResponseWriter, code int, msg string) {
	type ReturnVal struct {
		Error string `json:"error"`
	}
	
	respondWithJSON(w, code, ReturnVal{
		Error: msg,
	})
}

func respondWithJSON(w http.ResponseWriter, code int, payload interface{}) {
	data, err := json.Marshal(payload)

	if err != nil {
		log.Printf("Error marshalling JSON: %s", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	w.Write(data)
}

func (cfg *ApiConfig) middlewareMetricsInc(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg.fileserverHits.Add(1)
		next.ServeHTTP(w, r)
	})
}

func (cfg *ApiConfig) handlerMetrics(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type","text/html")
	w.WriteHeader(http.StatusOK)
	template := fmt.Sprintf(`
		<html>
			<body>
				<h1>Welcome, Chirpy Admin</h1>
				<p>Chirpy has been visited %d times!</p>
			</body>
		</html>
	`, cfg.fileserverHits.Load())

	w.Write([]byte(template))
}


func (cfg *ApiConfig) handlerReset(w http.ResponseWriter, r *http.Request) {
	if cfg.platform != "dev" {
		respondWithError(w, http.StatusForbidden, "Unauthorized to reset endpoint")
		return
	}

	err := cfg.db.DeleteAllUsers(r.Context())
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Error deleting all users in database")
		return
	}

	cfg.fileserverHits.Store(0)
	w.WriteHeader(http.StatusOK)
}

func (cfg *ApiConfig) handlerCreateUser(w http.ResponseWriter, r *http.Request) {
	type CreateUserRequest struct {
		Email string `json:"email"`
	}

	createUserReq := CreateUserRequest{}
	err := json.NewDecoder(r.Body).Decode(&createUserReq)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Error decoding JSON data")
		return
	}	

	user, err := cfg.db.CreateUser(r.Context(), createUserReq.Email)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Error inserting user to database")
		return
	}

	type User struct {
		ID uuid.UUID `json:"id"`
		CreatedAt time.Time `json:"created_at"`
		UpdatedAt time.Time `json:"updated_at"`
		Email string `json:"email"`
	}

	respondWithJSON(w, http.StatusCreated, User{
		ID: user.ID,
		CreatedAt: user.CreatedAt,
		UpdatedAt: user.UpdatedAt,
		Email: user.Email,
	})
}

func handlerReadiness(w http.ResponseWriter, r *http.Request) {
	w.Header().Add("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(http.StatusText(http.StatusOK)))
}

func (cfg *ApiConfig) handlerGetChirps(w http.ResponseWriter, r *http.Request) {
	chirps, err := cfg.db.GetChirps(r.Context())
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Error retrieving chirps")
		return
	}

	type Chirp struct {
		ID uuid.UUID `json:"id"`
		CreatedAt time.Time `json:"created_at"`
		UpdatedAt time.Time `json:"updated_at"`
		Body string `json:"body"`
		UserID uuid.UUID `json:"user_id"`
	}

	response := make([]Chirp, 0, len(chirps))

	for _, chirp := range chirps {
		response = append(response, Chirp{
			ID: chirp.ID,
			CreatedAt: chirp.CreatedAt,
			UpdatedAt: chirp.UpdatedAt,
			Body: chirp.Body,
			UserID: chirp.UserID,
		})
	}

	respondWithJSON(w, http.StatusOK, response)
}

func (cfg *ApiConfig) handlerGetChirp(w http.ResponseWriter, r *http.Request) {
	chirpUUIDStr := r.PathValue("chirpID")
	chirpUUID, err := uuid.Parse(chirpUUIDStr)

	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Error parsing chirp UUID")
		return
	}
	
	chirp, err := cfg.db.GetChirp(r.Context(), chirpUUID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			respondWithError(w, http.StatusNotFound, "Chirp not found")
			return
		}

		respondWithError(w, http.StatusInternalServerError, "Error retrieving chirp")
		return
	}

	type Chirp struct {
		ID uuid.UUID `json:"id"`
		CreatedAt time.Time `json:"created_at"`
		UpdatedAt time.Time `json:"updated_at"`
		Body string `json:"body"`
		UserID uuid.UUID `json:"user_id"`
	}

	respondWithJSON(w, http.StatusOK, Chirp{
		ID: chirp.ID,
		CreatedAt: chirp.CreatedAt,
		UpdatedAt: chirp.UpdatedAt,
		Body: chirp.Body,
		UserID: chirp.UserID,
	})
}

func (cfg *ApiConfig) handlerCreateChirp(w http.ResponseWriter, r *http.Request) {
	type ChirpRequest struct {
		Body string	`json:"body"`
		UserID uuid.UUID `json:"user_id"`
	}
	
	chirpReq := ChirpRequest{}
	err := json.NewDecoder(r.Body).Decode(&chirpReq)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Error decoding JSON data")	
		return
	}

	if len([]rune(chirpReq.Body)) > 140 {
		respondWithError(w, http.StatusBadRequest, "Chirp is too long")
		return
	}
	
	chirp, err := cfg.db.CreateChirp(r.Context(), database.CreateChirpParams{
		Body: chirpReq.Body,
		UserID: chirpReq.UserID,
	})

	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Error inserting chirp to database")
		return
	}

	type Chirp struct {
		ID uuid.UUID `json:"id"`
		CreatedAt time.Time `json:"created_at"`
		UpdatedAt time.Time `json:"updated_at"`
		Body string `json:"body"`
		UserID uuid.UUID `json:"user_id"`
	}

	respondWithJSON(w, http.StatusCreated, Chirp{
		ID: chirp.ID,
		CreatedAt: chirp.CreatedAt,
		UpdatedAt: chirp.UpdatedAt,
		Body: chirp.Body,
		UserID: chirp.UserID,
	})
}

func main() {
	err := godotenv.Load()
    if err != nil {
        log.Fatal("Error loading .env file")
    }

    dbURL := os.Getenv("DB_URL")	
	db, err := sql.Open("postgres", dbURL)

	if err != nil {
		log.Fatal(err)
	}

	dbQueries := database.New(db)

	apiCfg := ApiConfig{
		db: dbQueries,
		platform: os.Getenv("PLATFORM"),
	}

	const filepathRoot = "."
	const port = "8080"

	mux := http.NewServeMux()
	
	handler := http.StripPrefix("/app/", http.FileServer(http.Dir(filepathRoot)))
	wrapped := apiCfg.middlewareMetricsInc(handler)
	mux.Handle("/app/", wrapped)	

	mux.HandleFunc("GET /api/healthz", handlerReadiness)
	mux.HandleFunc("GET /admin/metrics", apiCfg.handlerMetrics) 
	mux.HandleFunc("POST /admin/reset", apiCfg.handlerReset)
	mux.HandleFunc("GET /api/chirps", apiCfg.handlerGetChirps)
	mux.HandleFunc("GET /api/chirps/{chirpID}", apiCfg.handlerGetChirp)
	mux.HandleFunc("POST /api/chirps", apiCfg.handlerCreateChirp)
	mux.HandleFunc("POST /api/users", apiCfg.handlerCreateUser)
	
	server := &http.Server{
		Addr: ":" + port,
		Handler: mux,
	}

	log.Printf("Serving files from %s on port: %s\n", filepathRoot, port)
	log.Fatal(server.ListenAndServe())
}





