// Common work activities across software, IT support, operations and office teams.
const taskDescriptions = [
  'Investigating the bug',
  'Information gathering',
  'Testing',
  'Bug fixing',
  'Debugging',
  'Feature development',
  'Code review',
  'Code refactoring',
  'Writing unit tests',
  'Integration testing',
  'Regression testing',
  'Manual testing',
  'Test automation',
  'Test case preparation',
  'Requirements analysis',
  'Requirements gathering',
  'Technical design',
  'High Level Design',
  'Low Level Design',
  'Solution design',
  'API development',
  'Database changes',
  'Performance optimization',
  'Security review',
  'Technical documentation',
  'Research and development',
  'Proof of concept',
  'Root cause analysis',
  'Troubleshooting',
  'Production support',
  'Incident investigation',
  'Incident resolution',
  'Ticket analysis',
  'Deployment',
  'Release preparation',
  'Environment setup',
  'System maintenance',
  'Monitoring and log analysis',
  'Daily stand-up',
  'Team meeting',
  'Client meeting',
  'Project planning',
  'Feature Planning',
  'Sprint planning',
  'Sprint review',
  'Sprint retrospective',
  'Task estimation',
  'Backlog refinement',
  'Project coordination',
  'Status update',
  'Preparing reports',
  'Data analysis',
  'Email and communication',
  'Knowledge sharing',
  'Training and learning',
  'Customer support',
  'Process improvement',
  'Administrative work',
]

export function suggestTaskDescriptions(value: string): string[] {
  const query = value.trim().toLowerCase().replace(/\s+/g, ' ')
  if (!query) return []

  const phraseMatches: string[] = []
  const wordMatches: string[] = []

  for (const description of taskDescriptions) {
    const normalized = description.toLowerCase()
    if (normalized === query) continue
    if (normalized.startsWith(query)) {
      phraseMatches.push(description)
    } else if (normalized.includes(` ${query}`) || normalized.includes(`-${query}`)) {
      wordMatches.push(description)
    }
  }

  return [...phraseMatches, ...wordMatches].slice(0, 5)
}
