export type UserRole = "USER" | "ADMIN";
export interface User {
  disciplines?: string[];
  id: string;
  firstName: string;
  lastName: string;
  email: string;
  phone: string;
  telegram: string;
  birthDate: string;
  role: UserRole;
  status?: "ACTIVE" | "BLOCKED";
  bio?: string;
  avatar?: string;
  createdAt?: string;
}
