package update

// PublicKeyBase64 es la clave pública ed25519 con la que se firman las versiones publicadas.
// La privada vive solo en el secreto PRINT_AGENT_SIGNING_KEY de GitHub Actions (y en la PC de
// quien publica, fuera del repo).
const PublicKeyBase64 = "dWK5w55Rr1nmMOBhnLOBGodeUPBJVXKRB1BoaMYJKiY="
