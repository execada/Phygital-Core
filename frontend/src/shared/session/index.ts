const key = "jwt_token";

export function getToken() {
  return sessionStorage.getItem(key) ?? localStorage.getItem(key);
}

export function removeToken() {
  sessionStorage.removeItem(key);
  localStorage.removeItem(key);
}

// Rotation preserves the current session scope. New sessions pass it explicitly.
export function setToken(
  token: string,
  remember = !sessionStorage.getItem(key) && !!localStorage.getItem(key),
) {
  const target = remember ? localStorage : sessionStorage;
  target.setItem(key, token);
  (remember ? sessionStorage : localStorage).removeItem(key);
}
