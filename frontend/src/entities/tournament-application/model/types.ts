export type Status = "NEW" | "APPROVED" | "REJECTED";
export interface TournamentApplication {
  id: string;
  teamId: string;
  teamName?: string;
  discipline?: string;
  tournamentName?: string;
  tournamentId: string;
  captainName: string;
  additionalInfo: string;
  status: Status;
  createdAt: string;
}
