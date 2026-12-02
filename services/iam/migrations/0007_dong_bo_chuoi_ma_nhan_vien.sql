-- Migration 0007: dong bo lai chuoi ma nhan vien voi du lieu thuc te.
--
-- Chuoi `employee_code_seq` cap ma nhan vien theo dang 'APX-000001'. Neu co
-- du lieu duoc them tu ben ngoai (nhap du lieu, chay lai cong cu, khoi dong lai
-- database tu file backup) ma khong di qua chuoi, chuoi se lech khoi thuc te.
--
-- Khi lech, `nextval` tra ve mot ma da co, gay loi "dieu lieu xung dot" khi
-- kich hoat ho so moi. Migration nay se dua chuoi ve dung tren gia tri lon
-- nhat dang co trong bang.
--
-- `setval` duoc goi bang `true` cho tham so thu ba: lan `nextval` tiep theo
-- tra ve gia tri lon nhat + 1, dung nghia la ma moi chua tung dung.

SELECT setval(
    'employee_code_seq',
    GREATEST(
        COALESCE((SELECT MAX(substr(employee_code, 5)::bigint) FROM users WHERE employee_code ~ '^APX-[0-9]{6}$'), 0),
        COALESCE((SELECT last_value FROM employee_code_seq), 0)
    ),
    true
);
