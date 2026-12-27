(function () {
  function hasScope(scopes, want) {
    if (!Array.isArray(scopes) || !scopes.length) return false;
    for (const s of scopes) {
      if (s === want || s === '*:*') return true;
      if (want.endsWith(':read') || want.endsWith(':write')) {
        const idx = want.lastIndexOf(':');
        const module = want.slice(0, idx);
        if (s === module + ':admin') return true;
      }
    }
    return false;
  }

  function hasAnyFeedbackScope(scopes) {
    return hasScope(scopes, 'feedback:read') || hasScope(scopes, 'feedback:write');
  }

  function canAssign(review, user) {
    return review.status_id === 1 && hasScope(user.scopes, 'feedback:admin');
  }

  function sameUser(a, b) {
    if (a == null || b == null) return false;
    return Number(a) === Number(b);
  }

  function canApprove(review, user) {
    if (review.status_id !== 2) return false;
    if (sameUser(review.assignee_id, user.id)) return true;
    if (hasScope(user.scopes, '*:*')) return true;
    return false;
  }

  function canReject(review, user) {
    if (review.status_id !== 1 && review.status_id !== 2) return false;
    if (!hasScope(user.scopes, 'feedback:write')) return false;
    if (review.status_id === 1) return hasScope(user.scopes, 'feedback:admin');
    const isAssignee = sameUser(review.assignee_id, user.id);
    const isSuperAdmin = hasScope(user.scopes, '*:*');
    return isAssignee || isSuperAdmin;
  }

  window.RBAC = { hasScope, hasAnyFeedbackScope, canAssign, canApprove, canReject };
})();