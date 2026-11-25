UPDATE expenses
SET date = substr(date, 1, 10)
WHERE typeof(date) = 'text' AND length(date) > 10;
