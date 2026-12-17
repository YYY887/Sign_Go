// This build-time flag selects desktop navigation only. API trust is enforced
// independently by the Go host; changing browser storage cannot enable it.
export const isDesktop = import.meta.env.VITE_SIGNHELPYOU_DESKTOP === 'true'
