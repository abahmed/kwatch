package reasons

// JobSchedulingBlocked is a Job whose controller creates no pods because
// the scheduling objects it names are missing or invalid (the Job's
// SchedulingBlocked condition).
const JobSchedulingBlocked = "JobSchedulingBlocked"
