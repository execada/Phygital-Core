export type InvitationStatus = "pending" | "accepted" | "declined" | "cancelled";
export interface TeamInvitation {
  id: string;
  teamId: string;
  teamName?: string;
  discipline?: string;
  senderId: string;
  recipientId: string;
  kind?: "invitation" | "join_request";
  senderName?: string;
  recipientName?: string;
  status: InvitationStatus;
  createdAt: string;
  respondedAt?: string;
}
