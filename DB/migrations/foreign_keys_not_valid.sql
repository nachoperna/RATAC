DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1
    FROM pg_constraint c
    JOIN pg_class t ON t.oid = c.conrelid
    JOIN pg_namespace n ON n.oid = t.relnamespace
    WHERE n.nspname = 'public'
      AND t.relname = 'pacientes'
      AND c.contype = 'u'
      AND c.conname = 'pacientes_protocolo_unique'
  ) THEN
    ALTER TABLE public.pacientes
      ADD CONSTRAINT pacientes_protocolo_unique UNIQUE (protocolo);
  END IF;
END $$;

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint
    WHERE conname = 'descripciones_microscopicas_pacientes'
      AND conrelid = to_regclass('public.descripciones_microscopicas')
  ) THEN
    ALTER TABLE public.descripciones_microscopicas
      ADD CONSTRAINT descripciones_microscopicas_pacientes
      FOREIGN KEY (pacientes_protocolo)
      REFERENCES public.pacientes (protocolo)
      ON UPDATE NO ACTION ON DELETE CASCADE
      NOT VALID;
  END IF;
END $$;

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint
    WHERE conname = 'imagenes_descripciones_microscopicas'
      AND conrelid = to_regclass('public.imagenes')
  ) THEN
    ALTER TABLE public.imagenes
      ADD CONSTRAINT imagenes_descripciones_microscopicas
      FOREIGN KEY (descripciones_microscopicas_descripcion,
                  descripciones_microscopicas_pacientes_protocolo)
      REFERENCES public.descripciones_microscopicas
        (descripcion, pacientes_protocolo)
      ON UPDATE NO ACTION ON DELETE CASCADE
      NOT VALID;
  END IF;
END $$;

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint
    WHERE conname = 'grado_oncologico_descripciones_microscopicas'
      AND conrelid = to_regclass('public.grado_oncologico')
  ) THEN
    ALTER TABLE public.grado_oncologico
      ADD CONSTRAINT grado_oncologico_descripciones_microscopicas
      FOREIGN KEY (descripciones_microscopicas_descripcion,
                  descripciones_microscopicas_pacientes_protocolo)
      REFERENCES public.descripciones_microscopicas
        (descripcion, pacientes_protocolo)
      ON UPDATE NO ACTION ON DELETE CASCADE
      NOT VALID;
  END IF;
END $$;
