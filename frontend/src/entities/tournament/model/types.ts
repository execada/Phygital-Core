export interface Tournament {
  id: string;
  publicNumber: string;
  updatedAt?: string;
  name: string;
  discipline: string;
  format: string;
  city: string;
  venue: string;
  shortDescription: string;
  description: string;
  startAt: string;
  endAt: string;
  registrationEndsAt: string;
  rules: string[];
  imageName?: string;
  imageUrl?: string;
  teamSize?: number;
  maxTeams?: number;
  status?: "UPCOMING" | "ONGOING" | "FINISHED";
}
